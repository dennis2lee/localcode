'use strict';

// Apps on this computer, in the Web UI: the right panel's Apps section and
// the window picker.
//
// What to get right: the section is drawn only while the setting is on and
// the daemon can reach this computer's windows, and it polls only the
// conversation on screen; the picker filters, greys the windows the daemon
// refuses and never connects one, and shows the daemon's refusal where the
// person is looking; Hold, Release and Disconnect reach their routes; an
// ended row says why; a window's title is drawn as text whatever it holds;
// and the model's first action in an app brings a hidden right panel back,
// so Hold is in reach, without a replay of old work doing the same.

const test = require('node:test');
const assert = require('node:assert/strict');

const { load, defaultRoutes } = require('./harness');

const ON = { apps: true, apps_available: true };

const notepad = (extra) => ({
  id: 'a1', title: 'notes.txt - Notepad', exe: 'notepad.exe', path: 'C:\\Windows\\System32\\notepad.exe', state: 'connected', ...extra,
});

const WINDOWS = [
  { token: 'tok-notepad', handle: 1, pid: 10, exe: 'notepad.exe', path: 'C:\\Windows\\System32\\notepad.exe', title: 'notes.txt - Notepad', class: 'Notepad' },
  { token: 'tok-edge', handle: 2, pid: 20, exe: 'msedge.exe', path: 'C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe', title: 'Inbox - Mail', class: 'Chrome_WidgetWin_1', browser: true,
    warn: 'The model can reach every tab of this window, signed in as you, including tabs opened later.' },
  { token: 'tok-term', handle: 3, pid: 30, exe: 'WindowsTerminal.exe', path: 'C:\\Program Files\\WindowsApps\\WindowsTerminal.exe', title: 'PowerShell', class: 'CASCADIA_HOSTING_WINDOW_CLASS',
    refused: 'a terminal: the model would reach localcode itself through it' },
  { token: 'tok-calc', handle: 4, pid: 40, exe: 'CalculatorApp.exe', path: 'C:\\Program Files\\WindowsApps\\Microsoft.WindowsCalculator\\CalculatorApp.exe', title: 'Calculator', class: 'ApplicationFrameWindow' },
];

// open loads the page with the setting on and the daemon able to reach
// windows, unless extra says otherwise, and answers the apps routes from
// the functions given.
async function open({ settings = {}, poll = () => ({ available: true, apps: [notepad()] }), windows = WINDOWS, routes = {}, localStorage } = {}) {
  const app = await load({
    localStorage,
    routes: {
      'GET /api/settings': { ...defaultRoutes()['GET /api/settings'], ...ON, ...settings },
      'GET /api/sessions/*/apps': (_body, req) => poll(req.path.split('/')[3]),
      'GET /api/apps/windows': () => windows,
      'POST /api/sessions/*/apps/connect': (body) => notepad({ id: 'a2', title: 'connected', token: body.token }),
      'POST /api/sessions/*/apps/*/hold': (body, req) => ({ app: req.path.split('/')[5], held: body.held }),
      'DELETE /api/sessions/*/apps/*': { status: 204 },
      ...routes,
    },
  });
  await app.settle();
  return app;
}

const appsCalls = (app) => app.calls.filter((c) => /\/apps(\/|$)/.test(c.path));
const rows = (app) => app.el('apps-list').querySelectorAll('.app-row');
const rowTexts = (app) => [...rows(app)].map((r) => r.querySelector('.title').textContent);
const pickerRows = (app) => [...app.el('apps-windows').querySelectorAll('.apps-window')];
const pickerTitles = (app) => pickerRows(app).map((r) => r.querySelector('.title').textContent);
const button = (row, cls) => row.querySelector(`.${cls}`);

async function openPicker(app, filter = '') {
  app.type(filter ? `/connect-app ${filter}` : '/connect-app');
  app.press('Enter');
  await app.settle();
}

test('the section is drawn only with the setting on and windows in reach, and polls only then', async () => {
  for (const [what, settings] of [
    ['the setting off', { apps: false }],
    ['no windows in reach (not Windows, elevated, a remote listener)', { apps_available: false, apps_reason: 'Windows only' }],
    ['a daemon that does not say', { apps_available: undefined }],
  ]) {
    const app = await open({ settings });
    assert.equal(app.el('apps-section').hidden, true, `${what}: the section is drawn`);
    assert.equal(appsCalls(app).length, 0, `${what}: the page asked the daemon about apps`);
  }
  const app = await open();
  assert.equal(app.el('apps-section').hidden, false);
  assert.ok(appsCalls(app).some((c) => c.method === 'GET' && c.path === '/api/sessions/sess-1/apps'),
    'the section did not poll its conversation');
  assert.deepEqual(rowTexts(app), ['notes.txt - Notepad']);
  assert.equal(app.internals.APPS_POLL_MS, 2000);
});

test('the section polls again on its clock, and stops when the setting goes off', async () => {
  let polls = 0;
  const app = await open({ poll: () => { polls++; return { available: true, apps: [] }; } });
  const before = polls;
  await app.wait(2300);
  await app.settle();
  assert.ok(polls > before, 'no second poll after the poll period');
  const stream = app.streams.find((s) => !s.closed && /\/events(\?|$)/.test(s.url));
  stream.emit({ type: 'settings.changed', data: { apps: false } });
  await app.settle();
  assert.equal(app.el('apps-section').hidden, true);
  const stopped = polls;
  await app.wait(2300);
  await app.settle();
  assert.equal(polls, stopped, 'the section went on polling with the setting off');
});

test('opening another conversation shows only that conversation\'s apps', async () => {
  let slow = null;
  const app = await open({
    poll: (sid) => {
      if (sid === 'sess-1') return { available: true, apps: [notepad({ id: 'a1', title: 'mine' })] };
      return new Promise((resolve) => { slow = () => resolve({ available: true, apps: [notepad({ id: 'a9', title: 'theirs' })] }); });
    },
  });
  assert.deepEqual(rowTexts(app), ['mine']);
  app.internals.selectSession('sess-2', 'general-purpose', '/tmp/workspace');
  await app.settle();
  // Nothing of the conversation left behind stays on screen while the
  // new one's answer is on its way.
  assert.deepEqual(rowTexts(app), []);
  assert.ok(appsCalls(app).some((c) => c.path === '/api/sessions/sess-2/apps'), 'the new conversation was not polled');
  slow();
  await app.settle();
  assert.deepEqual(rowTexts(app), ['theirs']);

  // A picker open over one conversation does not connect a window to the
  // next one.
  await openPicker(app);
  assert.equal(app.internals.appsPicker.isOpen, true);
  app.internals.selectSession('sess-1', 'general-purpose', '/tmp/workspace');
  await app.settle();
  assert.equal(app.internals.appsPicker.isOpen, false, 'the picker stayed open over another conversation');
});

test('an answer for the conversation left behind is not drawn over the one on screen', async () => {
  let release = null;
  const app = await load({
    routes: {
      'GET /api/settings': { ...defaultRoutes()['GET /api/settings'], ...ON },
      'GET /api/sessions/*/apps': (_b, req) => {
        if (req.path.includes('sess-1')) return new Promise((resolve) => { release = () => resolve({ available: true, apps: [notepad({ title: 'old' })] }); });
        return { available: true, apps: [notepad({ id: 'a5', title: 'new' })] };
      },
    },
  });
  await app.settle();
  app.internals.selectSession('sess-2', 'general-purpose', '/tmp/workspace');
  await app.settle();
  assert.deepEqual(rowTexts(app), ['new']);
  release();
  await app.settle();
  assert.deepEqual(rowTexts(app), ['new'], 'the late answer for sess-1 replaced sess-2\'s rows');
});

test('Hold, Release and Disconnect send their requests', async () => {
  let heldNow = [];
  const app = await open({ poll: () => ({ available: true, apps: [notepad()], held: heldNow }) });
  let row = rows(app)[0];
  assert.equal(button(row, 'apps-hold').textContent, 'Hold');
  assert.ok(row.querySelector('.ssh-dot').classList.contains('connected'));

  button(row, 'apps-hold').click();
  heldNow = ['a1'];
  await app.settle();
  assert.deepEqual(app.callsTo('POST', /\/apps\/a1\/hold$/).map((c) => [c.path, c.body]),
    [['/api/sessions/sess-1/apps/a1/hold', { held: true }]]);
  row = rows(app)[0];
  assert.equal(button(row, 'apps-hold').textContent, 'Release');
  assert.equal(button(row, 'apps-hold').getAttribute('aria-pressed'), 'true');
  // An amber square while held.
  assert.ok(row.querySelector('.ssh-dot').classList.contains('held'));
  assert.match(row.querySelector('.why').textContent, /held/);

  button(row, 'apps-hold').click();
  heldNow = [];
  await app.settle();
  assert.deepEqual(app.callsTo('POST', /\/apps\/a1\/hold$/).map((c) => c.body.held), [true, false]);
  assert.equal(button(rows(app)[0], 'apps-hold').textContent, 'Hold');

  button(rows(app)[0], 'apps-disconnect').click();
  await app.settle();
  assert.deepEqual(app.callsTo('DELETE', /\/apps\//).map((c) => c.path), ['/api/sessions/sess-1/apps/a1']);
});

test('a release the daemon refuses stays held, and says why', async () => {
  const app = await open({
    poll: () => ({ available: true, apps: [notepad({ held: true })] }),
    routes: {
      'POST /api/sessions/*/apps/*/hold': { status: 409, body: { error: 'press a key or click at this computer, then release it' } },
    },
  });
  const row = rows(app)[0];
  assert.equal(button(row, 'apps-hold').textContent, 'Release', 'a row that says it is held is not drawn held');
  button(row, 'apps-hold').click();
  await app.settle();
  assert.equal(button(rows(app)[0], 'apps-hold').textContent, 'Release');
  assert.equal(app.el('apps-error').hidden, false);
  assert.equal(app.el('apps-error').textContent, 'Not released: press a key or click at this computer, then release it');
});

test('an ended row shows why, and offers removing it rather than holding it', async () => {
  const app = await open({ poll: () => ({ available: true, apps: [notepad({ state: 'ended', ended: 'the window closed' })] }) });
  const row = rows(app)[0];
  assert.ok(row.classList.contains('ended'));
  assert.ok(row.querySelector('.ssh-dot').classList.contains('ended'));
  assert.equal(row.querySelector('.why').textContent, 'ended: the window closed');
  assert.equal(button(row, 'apps-hold'), null, 'an ended row offers Hold');
  assert.equal(button(row, 'apps-disconnect').textContent, 'Remove');
});

test('the daemon saying apps cannot work now is said in the section', async () => {
  const app = await open({ poll: () => ({ available: false, reason: 'the screen is locked', apps: [notepad({ state: 'locked' })] }) });
  assert.equal(app.el('apps-error').hidden, false);
  assert.equal(app.el('apps-error').textContent, 'Apps are not available now: the screen is locked');
  // Still listed: connections stay through a lock.
  assert.deepEqual(rowTexts(app), ['notes.txt - Notepad']);
  assert.equal(rows(app)[0].querySelector('.why').textContent, 'locked');
});

test('a title with markup in it stays text, in the section and in the picker', async () => {
  const evil = '<img src=x onerror=alert(1)><b>Untitled</b>';
  const app = await open({
    poll: () => ({ available: true, apps: [notepad({ title: evil })] }),
    windows: [{ ...WINDOWS[0], title: evil, warn: '<i>warned</i>' }],
  });
  const html = app.el('apps-list').innerHTML;
  assert.ok(!html.includes('<img'), html);
  assert.ok(!html.includes('<b>'), html);
  assert.ok(html.includes('&lt;img src=x onerror=alert(1)&gt;'), html);
  assert.equal(rowTexts(app)[0], evil);

  await openPicker(app);
  const picker = app.el('apps-windows').innerHTML;
  assert.ok(!picker.includes('<img'), picker);
  assert.ok(!picker.includes('<i>'), picker);
  assert.equal(pickerTitles(app)[0], evil);
});

test('+ connect app opens the picker on every window, and Connect connects the selected one', async () => {
  const connected = [];
  const app = await open({
    poll: () => ({ available: true, apps: [notepad(), ...connected] }),
    routes: {
      'POST /api/sessions/*/apps/connect': (body) => {
        const row = notepad({ id: 'a2', title: 'connected', token: body.token });
        connected.push(row);
        return row;
      },
    },
  });
  app.el('apps-connect-btn').click();
  await app.settle();
  assert.equal(app.internals.appsPicker.isOpen, true);
  assert.equal(app.document.activeElement, app.el('apps-filter'));
  assert.deepEqual(pickerTitles(app), ['notes.txt - Notepad', 'Inbox - Mail', 'PowerShell', 'Calculator']);
  // The full path is the tooltip; the browser's warning is on its row.
  assert.equal(pickerRows(app)[1].title, WINDOWS[1].path);
  assert.match(pickerRows(app)[1].querySelector('.warn').textContent, /every tab of this window/);
  // The first window that can be connected is selected.
  assert.ok(pickerRows(app)[0].classList.contains('selected'));

  pickerRows(app)[3].click();
  assert.ok(pickerRows(app)[3].classList.contains('selected'));
  app.el('apps-connect').click();
  await app.settle();
  assert.deepEqual(app.callsTo('POST', '/api/sessions/sess-1/apps/connect').map((c) => c.body), [{ token: 'tok-calc' }]);
  assert.equal(app.internals.appsPicker.isOpen, false);
  assert.ok(rowTexts(app).includes('connected'), 'the connected window is not in the section');
});

test('the filter narrows by title, program and path', async () => {
  const app = await open();
  await openPicker(app);
  const filter = app.el('apps-filter');
  for (const [typed, want] of [
    ['notes', ['notes.txt - Notepad']],
    ['MSEDGE', ['Inbox - Mail']],
    ['WindowsApps', ['PowerShell', 'Calculator']],
    ['windowsapps calc', ['Calculator']],
    ['nothing-like-this', []],
  ]) {
    filter.value = typed;
    filter.fire('input');
    assert.deepEqual(pickerTitles(app), want, typed);
  }
  assert.match(app.el('apps-windows').textContent, /No window matches "nothing-like-this"/);
  assert.equal(app.el('apps-connect').disabled, true, 'Connect is offered with nothing to connect');
});

test('a refused window is greyed with its reason, and cannot be selected or connected', async () => {
  const app = await open();
  await openPicker(app, 'powershell');
  const [row] = pickerRows(app);
  assert.ok(row.classList.contains('refused'));
  assert.equal(row.getAttribute('aria-disabled'), 'true');
  assert.equal(row.querySelector('.reason').textContent, 'Cannot be connected: a terminal: the model would reach localcode itself through it');
  row.click();
  assert.equal(row.classList.contains('selected'), false);
  assert.ok(!pickerRows(app)[0].classList.contains('selected'));
  assert.equal(app.el('apps-connect').disabled, true);
  app.el('apps-filter').fire('keydown', { key: 'Enter' });
  app.el('apps-connect').click();
  await app.settle();
  assert.equal(app.callsTo('POST', '/api/sessions/sess-1/apps/connect').length, 0, 'a refused window was sent to connect');
});

test('the arrows move between the windows that can be picked, and Enter connects', async () => {
  const app = await open();
  await openPicker(app);
  const filter = app.el('apps-filter');
  filter.fire('keydown', { key: 'ArrowDown' });
  filter.fire('keydown', { key: 'ArrowDown' });
  // Over the refused terminal, to the calculator.
  assert.ok(pickerRows(app)[3].classList.contains('selected'));
  filter.fire('keydown', { key: 'ArrowDown' });
  assert.ok(pickerRows(app)[3].classList.contains('selected'), 'the selection wrapped or left the list');
  filter.fire('keydown', { key: 'ArrowUp' });
  assert.ok(pickerRows(app)[1].classList.contains('selected'));
  filter.fire('keydown', { key: 'Enter' });
  await app.settle();
  assert.deepEqual(app.callsTo('POST', '/api/sessions/sess-1/apps/connect').map((c) => c.body.token), ['tok-edge']);
});

test('the daemon\'s refusal to connect is shown in the dialog, which stays open', async () => {
  const app = await open({
    routes: {
      'POST /api/sessions/*/apps/connect': { status: 409, body: { error: 'this window is connected to "other session"' } },
    },
  });
  await openPicker(app, 'notes');
  app.el('apps-connect').click();
  await app.settle();
  assert.equal(app.internals.appsPicker.isOpen, true);
  const note = app.el('apps-modal-note');
  assert.equal(note.textContent, 'Not connected: this window is connected to "other session"');
  assert.ok(note.classList.contains('err'));
  assert.equal(app.el('apps-connect').disabled, false, 'Connect stayed disabled after the refusal');

  // A plain-text refusal is shown without the method and path.
  const plain = await open({
    routes: { 'POST /api/sessions/*/apps/connect': { status: 400, raw: 'the window has changed since it was listed', contentType: 'text/plain' } },
  });
  await openPicker(plain, 'notes');
  plain.el('apps-connect').click();
  await plain.settle();
  assert.equal(plain.el('apps-modal-note').textContent, 'Not connected: the window has changed since it was listed');
});

test('a list the daemon refuses is said in the dialog', async () => {
  const app = await open({ routes: { 'GET /api/apps/windows': { status: 403, body: { error: 'apps answer only a client on this computer' } } } });
  await openPicker(app);
  assert.equal(app.el('apps-modal-note').textContent, 'The windows could not be listed: apps answer only a client on this computer');
  assert.deepEqual(pickerTitles(app), []);
});

test('Escape and Cancel put the picker away without stopping the turn', async () => {
  const app = await open({ routes: { 'POST /api/sessions/*/cancel': { status: 202 } } });
  app.state.waiting = true;
  await openPicker(app);
  assert.equal(app.internals.appsPicker.isOpen, true, '/connect-app did not open the picker during a turn');
  assert.equal(app.internals.anyModalOpen(), true);
  // As a browser delivers it: to the field, then to the document.
  app.el('apps-filter').fire('keydown', { key: 'Escape' });
  app.doc.fire('keydown', { key: 'Escape', target: app.el('apps-filter') });
  await app.settle();
  assert.equal(app.internals.appsPicker.isOpen, false);
  assert.equal(app.callsTo('POST', /\/cancel$/).length, 0, 'Escape in the picker stopped the turn');

  await openPicker(app);
  app.el('apps-cancel').click();
  assert.equal(app.internals.appsPicker.isOpen, false);
  assert.equal(app.callsTo('POST', '/api/sessions/sess-1/apps/connect').length, 0);
});

test('/connect-app and /apps connect open the picker with the filter filled; the rest of /apps goes to the daemon', async () => {
  for (const [typed, filter] of [
    ['/connect-app', ''],
    ['/connect-app note', 'note'],
    ['/apps connect', ''],
    ['/APPS Connect  inbox mail ', 'inbox mail'],
  ]) {
    const app = await open();
    app.type(typed);
    app.press('Enter');
    await app.settle();
    assert.equal(app.internals.appsPicker.isOpen, true, typed);
    assert.equal(app.el('apps-filter').value, filter, typed);
    assert.equal(app.callsTo('POST', /\/messages$/).length, 0, `${typed} reached the daemon as a message`);
  }
  for (const typed of ['/apps', '/apps list', '/apps hold a1', '/apps release a1', '/apps disconnect a1', '/connect-apps']) {
    const app = await open();
    app.type(typed);
    app.press('Enter');
    await app.settle();
    assert.equal(app.internals.appsPicker.isOpen, false, `${typed} opened the picker`);
    assert.deepEqual(app.callsTo('POST', /\/messages$/).map((c) => c.body.text), [typed], `${typed} did not go to the daemon`);
  }
});

test('/connect-app with the setting off or out of reach says so, and opens nothing', async () => {
  for (const [settings, want] of [
    [{ apps: false }, /Apps on this computer is off\. Turn it on in Settings, Tools, or with \/apps on\./],
    [{ apps_available: false, apps_reason: 'localcode is running elevated' }, /not available here: localcode is running elevated/],
  ]) {
    const app = await open({ settings });
    app.type('/connect-app');
    app.press('Enter');
    await app.settle();
    assert.equal(app.internals.appsPicker.isOpen, false);
    assert.match(app.transcript(), want);
    assert.equal(appsCalls(app).length, 0);
  }
});

test('the picker opens while the model waits on a question, and the question keeps its answer', async () => {
  const app = await open({ routes: { 'POST /api/sessions/*/input/*': { status: 200, body: { status: 'resolved' } } } });
  app.sse.emit({ type: 'input.request', seq: 5, data: { id: 'q1', question: 'Connect Notepad, then say when', options: [] } });
  await app.settle();
  await openPicker(app, 'notes');
  assert.equal(app.internals.appsPicker.isOpen, true);
  assert.equal(app.callsTo('POST', /\/input\//).length, 0, '/connect-app was sent as the answer');
  assert.equal(app.state.sessionID, 'sess-1');
  assert.equal(app.internals.session.pendingAsk, 'q1', 'the question lost its box');
});

test('/connect-app completes, and /help names the picker', async () => {
  const app = await open();
  const input = app.type('/conn');
  input.fire('input');
  app.press('ArrowRight');
  assert.equal(input.value, '/connect-app');
  assert.ok(app.helpLines().some((l) => l.includes('/connect-app [filter]') && l.includes('/apps connect [filter]')));
});

const toolStart = (input, at = new Date()) => ({
  type: 'tool.start', timestamp: at.toISOString(),
  data: { tool_use_id: `t-${Math.random()}`, name: 'apps', input: JSON.stringify(input) },
});

test('the model\'s first action in an app shows a hidden right panel, once', async () => {
  const app = await open();
  app.el('toggle-right').click();
  assert.ok(app.el('right-panel').classList.contains('collapsed'));

  // Reading asks nothing and moves nothing.
  app.sse.emit(toolStart({ action: 'read', app: 'a1' }));
  app.sse.emit(toolStart({ action: 'screenshot', app: 'a1' }));
  await app.settle();
  assert.ok(app.el('right-panel').classList.contains('collapsed'), 'a read brought the panel back');

  app.sse.emit(toolStart({ action: 'click', app: 'a1', element: 'e12' }));
  await app.settle();
  assert.equal(app.el('right-panel').classList.contains('collapsed'), false, 'acting in an app left the panel hidden');
  assert.equal(app.el('toggle-right').getAttribute('aria-expanded'), 'true');
  assert.equal(JSON.parse(app.storage.get('localcode.panelWidths')).rightCollapsed, false);

  // Hidden again by the person: the next action in the same app leaves
  // that choice alone.
  app.el('toggle-right').click();
  app.sse.emit(toolStart({ action: 'type', app: 'a1', text: 'hello' }));
  await app.settle();
  assert.ok(app.el('right-panel').classList.contains('collapsed'), 'the panel was forced open a second time');
});

test('a replayed action, or one with the setting off, leaves the panel as it is', async () => {
  const app = await open();
  app.el('toggle-right').click();
  app.sse.emit(toolStart({ action: 'click', app: 'a1' }, new Date(Date.now() - 10 * 60 * 1000)));
  await app.settle();
  assert.ok(app.el('right-panel').classList.contains('collapsed'), 'an action from ten minutes ago opened the panel');

  const off = await open({ settings: { apps: false } });
  off.el('toggle-right').click();
  off.sse.emit(toolStart({ action: 'click', app: 'a1' }));
  await off.settle();
  assert.ok(off.el('right-panel').classList.contains('collapsed'));
});
