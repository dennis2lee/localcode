'use strict';
// A prompt sent before the page has opened a conversation.
//
// The page opens one as it starts, after it has the list. A prompt typed
// and sent before that went to /api/sessions/null/messages, which the
// daemon answers 404, and the text was gone from the box. Found by
// TestTheWebUIRunsInARealBrowser under the gate's load.

const test = require('node:test');
const assert = require('node:assert/strict');
const { load, defaultRoutes } = require('./harness');

test('a prompt sent before a conversation is open waits in the box and goes once one is', async () => {
  let open;
  const opened = new Promise((resolve) => { open = resolve; });
  const sessions = defaultRoutes()['GET /api/sessions'];
  const app = await load({
    init: false,
    routes: { 'GET /api/sessions': async () => { await opened; return sessions; } },
  });
  await app.settle();
  app.type('hello');
  app.press('Enter');
  await app.settle();
  const sent = () => app.calls.filter((c) => c.method === 'POST' && /\/messages$/.test(c.path));
  assert.equal(sent().length, 0, 'nothing is sent while no conversation is open');
  assert.equal(app.el('input').value, 'hello', 'the text waits in the box');

  // A second Enter while it waits sends nothing more.
  app.press('Enter');
  open();
  for (let i = 0; i < 100 && sent().length === 0; i++) await app.wait(50);
  await app.settle();
  await app.wait(300);
  assert.equal(sent().length, 1, 'it goes once, when the conversation is open');
  assert.equal(sent()[0].path, '/api/sessions/sess-1/messages');
  assert.equal(sent()[0].body.text, 'hello');
  assert.ok(!app.calls.some((c) => c.path.includes('/null/')), 'nothing went to a conversation called null');
});

test('text typed before a conversation is open is in its box once it is', async () => {
  let open;
  const opened = new Promise((resolve) => { open = resolve; });
  const sessions = defaultRoutes()['GET /api/sessions'];
  const app = await load({
    init: false,
    routes: { 'GET /api/sessions': async () => { await opened; return sessions; } },
  });
  await app.settle();
  app.type('half a thought');
  open();
  for (let i = 0; i < 100 && !app.state.sessionID; i++) await app.wait(50);
  await app.settle();
  assert.equal(app.state.sessionID, 'sess-1');
  assert.equal(app.el('input').value, 'half a thought');
});
