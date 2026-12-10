'use strict';

// Final review of the fixes (FIX3).

const test = require('node:test');
const assert = require('node:assert/strict');
const { load, defaultRoutes } = require('./harness');

const twoSessions = () => [
  { id: 'sess-1', title: 'one', agent: 'general-purpose', workspace: '/w1' },
  { id: 'sess-2', title: 'two', agent: 'plan', workspace: '/w2' },
];

// A long conversation opens at its tail (?tail=400), so the recall list
// takes the tail's prompts and notes the newest sequence. "Show earlier"
// (openWholeTranscript) replays the log from sequence 1: every earlier
// prompt has a lower sequence than the one noted and is skipped, so Up
// never reaches a prompt older than the tail, with the whole conversation
// on screen. The whole replay now fills the list again, in order.
test('the whole transcript gives recall its earlier prompts', async () => {
  const app = await load();
  // The tail the daemon cut to.
  app.sse.emit({ seq: 900, type: 'message.user', data: { text: 'late prompt' } });
  app.sse.emit({ seq: 901, type: 'turn.done', data: {} });
  await app.settle();
  assert.deepEqual([...app.state.history], ['late prompt']);
  const btn = app.el('transcript').querySelector('.earlier-btn');
  assert.ok(btn, 'no banner for a transcript that starts at sequence 900');
  btn.click();
  await app.settle();
  app.sse.emit({ seq: 1, type: 'message.user', data: { text: 'early prompt' } });
  app.sse.emit({ seq: 2, type: 'turn.done', data: {} });
  app.sse.emit({ seq: 900, type: 'message.user', data: { text: 'late prompt' } });
  app.sse.emit({ seq: 901, type: 'turn.done', data: {} });
  await app.settle();
  assert.deepEqual([...app.state.history], ['early prompt', 'late prompt']);
});

// This page is deleting another conversation (the confirm answered, the
// DELETE under way) when the conversation on screen is deleted in another
// window. deletingHere is a count for the page, not for the conversation
// being deleted, so session.deleted leaves the page on the id that is gone.
test('the conversation on screen deleted elsewhere while this page deletes another', async () => {
  let sessions = twoSessions().concat([{ id: 'sess-3', title: 'three', agent: 'plan', workspace: '/w3' }]);
  let release;
  const held = new Promise((r) => { release = r; });
  const app = await load({
    routes: {
      ...defaultRoutes(),
      'GET /api/sessions': () => sessions,
      'DELETE /api/sessions/sess-3': async () => {
        await held;
        sessions = sessions.filter((s) => s.id !== 'sess-3');
        return { status: 204 };
      },
    },
  });
  assert.equal(app.state.sessionID, 'sess-1');
  const answered = app.deleteSessionConfirm({ id: 'sess-3', title: 'three' });
  await app.settle();
  app.el('prompt-ok').click();
  await app.settle();
  // Another window deletes the conversation this page shows.
  sessions = sessions.filter((s) => s.id !== 'sess-1');
  app.sse.emit({ type: 'session.deleted', data: { session: 'sess-1' } });
  await app.settle();
  release();
  await answered;
  await app.wait(300);
  await app.settle();
  assert.notEqual(app.state.sessionID, 'sess-1', 'the page is still on the conversation deleted elsewhere');
});

// "/rewind" and a line break is a prompt to the daemon, which matches the
// name alone or with a space. The page took it as its own /rewind, and the
// next rewind, from another client, put its prompt in this box.
test('a prompt that only starts with /rewind does not ask for the undone prompt', async () => {
  const app = await load();
  app.type('/rewind\nthe parser');
  await app.sendMessage();
  await app.settle();
  app.sse.emit({ type: 'rewound', data: { prompt: 'write the parser, but in one pass' } });
  assert.equal(app.el('input').value, '');
});

// Delete all hears of the conversation on screen going, and starts the
// one new conversation itself: the event does not start a second.
test('delete all starts one conversation when the stream reports the one on screen deleted', async () => {
  let sessions = twoSessions();
  let created = 0;
  const app = await load({
    routes: {
      ...defaultRoutes(),
      'GET /api/sessions': () => sessions,
      'DELETE /api/sessions': () => {
        sessions = [];
        app.sse.emit({ type: 'session.deleted', data: { session: 'sess-1' } });
        return { status: 204 };
      },
      'POST /api/sessions': async () => {
        created++;
        const made = { id: `new-${created}`, title: '', agent: 'general-purpose', workspace: '/w1' };
        await new Promise((r) => setTimeout(r, 100));
        sessions = [made];
        return made;
      },
    },
  });
  assert.equal(app.state.sessionID, 'sess-1');
  app.el('delete-all-sessions-btn').click();
  await app.settle();
  app.el('prompt-ok').click();
  await app.wait(400);
  await app.settle();
  assert.equal(created, 1, `conversations started: ${created}`);
});
