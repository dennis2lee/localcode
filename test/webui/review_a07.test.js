'use strict';

// Found by review (A07): state across a conversation switch, a delete in
// another window, and a replay. Each test failed before its fix, and the
// comment above it says what the defect was.

const test = require('node:test');
const assert = require('node:assert/strict');
const { load, defaultRoutes } = require('./harness');

const twoSessions = () => [
  { id: 'sess-1', title: 'one', agent: 'general-purpose', workspace: '/w1' },
  { id: 'sess-2', title: 'two', agent: 'plan', workspace: '/w2' },
];

// daemon.replaced is remembered on the per-conversation state, which a
// switch to another conversation wipes. The old daemon keeps its streams
// until the running turn has drained (handoff.go Retire: waitForTurns, then
// EndAllStreams), so there is time to switch. The stream the switch opens
// lands on the new daemon, and nothing reloads the page.
test('a switch after daemon.replaced still loads the new interface', async () => {
  const app = await load({ routes: { ...defaultRoutes(), 'GET /api/sessions': twoSessions } });
  assert.equal(app.state.sessionID, 'sess-1');
  app.sse.emit({ type: 'daemon.replaced', data: { version: '9.9.9', pid: 4242 } });
  await app.settle();
  assert.equal(app.reloads, 0);

  // The person opens another conversation while the old daemon drains.
  app.selectSession('sess-2', 'plan', '/w2');
  await app.settle();
  // That stream was opened against the address the new daemon holds.
  assert.ok(app.sse.url.includes('/api/sessions/sess-2/'), app.sse.url);
  assert.equal(app.state.connected, true);
  // The old stream ending changes nothing either: the page closed it.
  await app.wait(1500);
  assert.equal(app.reloads, 1, 'the page went on running the replaced daemon\'s interface');
});

// the conversation on screen is deleted in another window. The page
// moves to the first one left, without that conversation's agent.
test('a conversation deleted elsewhere: the next one opens with its own agent', async () => {
  let sessions = twoSessions();
  const app = await load({ routes: { ...defaultRoutes(), 'GET /api/sessions': () => sessions } });
  assert.equal(app.state.sessionID, 'sess-1');
  assert.equal(app.state.currentAgent, 'general-purpose');
  assert.equal(app.el('agent-select').value, 'general-purpose');

  sessions = [twoSessions()[1]];
  app.sse.emit({ type: 'session.deleted', data: { session: 'sess-1' } });
  await app.settle();
  assert.equal(app.state.sessionID, 'sess-2');
  const shown = `state=${app.state.currentAgent} dropdown=${app.el('agent-select').value} status=${JSON.stringify(app.el('status-text').textContent)}`;
  assert.equal(app.state.currentAgent, 'plan', shown);
  assert.equal(app.el('agent-select').value, 'plan', shown);
});

// the last conversation is deleted in another window. This page's own
// delete starts a new conversation (deleteSessionConfirm); the event's
// handler leaves the page on the id that is gone.
test('the only conversation deleted elsewhere: the page does not stay on it', async () => {
  let sessions = [twoSessions()[0]];
  const app = await load({ routes: { ...defaultRoutes(), 'GET /api/sessions': () => sessions } });
  assert.equal(app.state.sessionID, 'sess-1');
  sessions = [];
  app.sse.emit({ type: 'session.deleted', data: { session: 'sess-1' } });
  await app.settle();
  assert.notEqual(app.state.sessionID, 'sess-1', `still on the deleted conversation; POST /api/sessions calls: ${app.callsTo('POST', '/api/sessions').length}`);
});

// Up/Down recall is kept per conversation across a switch, and the
// replay that opens the conversation again adds every prompt a second time.
test('coming back to a conversation does not double its recall list', async () => {
  const app = await load({ routes: { ...defaultRoutes(), 'GET /api/sessions': twoSessions } });
  const replay = () => {
    app.sse.emit({ seq: 1, type: 'message.user', data: { text: 'first prompt' } });
    app.sse.emit({ seq: 2, type: 'turn.done', data: {} });
    app.sse.emit({ seq: 3, type: 'message.user', data: { text: 'second prompt' } });
    app.sse.emit({ seq: 4, type: 'turn.done', data: {} });
  };
  replay();
  await app.settle();
  assert.deepEqual([...app.state.history], ['first prompt', 'second prompt']);
  app.selectSession('sess-2', 'plan', '/w2');
  await app.settle();
  app.selectSession('sess-1', 'general-purpose', '/w1');
  await app.settle();
  replay(); // the daemon replays the tail on the new stream
  await app.settle();
  assert.deepEqual([...app.state.history], ['first prompt', 'second prompt']);
});

// a question from the model is waiting, and Enter is pressed with only
// an image attached. The image is not sent, and the question is answered
// with an empty string.
test('an image alone is not sent as an empty answer to the model\'s question', async () => {
  const app = await load({ routes: { ...defaultRoutes(), 'POST /api/sessions/*/input/*': { status: 204 } } });
  app.sse.emit({ seq: 1, type: 'input.request', data: { id: 'q1', question: 'Which one?', options: ['a', 'b'] } });
  await app.settle();
  // Through the paste path, as a person attaches one.
  const png = { type: 'image/png', size: 4, name: 'x.png', base64: 'AAAA' };
  await app.handlePaste({ clipboardData: { items: [{ kind: 'file', type: 'image/png', getAsFile: () => png }] }, preventDefault() {} });
  assert.equal(app.getAttachedImages().length, 1, 'the image was not attached');
  app.type('');
  await app.sendMessage();
  await app.settle();
  const answers = app.calls.filter((c) => c.method === 'POST' && /\/input\/q1$/.test(c.path));
  assert.deepEqual(answers.map((c) => c.body), [], 'an empty answer was sent to the model');
});

// find lowercases the text and uses the offsets in the original. One
// letter whose lowercase is longer (U+0130) moves every later match.
test('a match after a capital dotted I is marked where it is', async () => {
  const app = await load({ init: false });
  const { findMatches } = app.internals;
  const text = 'İstanbul İzmir: the parser';
  const got = findMatches([text], 'parser');
  assert.equal(got.length, 1);
  assert.equal(text.slice(got[0].start, got[0].end), 'parser');
});

// The log keeps every rewound event, and opening a conversation replays
// them. Only the /rewind this page sent gives its prompt back to the box.
test('a replayed rewind does not put its prompt in the box', async () => {
  const app = await load();
  app.sse.emit({ seq: 1, type: 'message.user', data: { text: 'delete the staging database' } });
  app.sse.emit({ seq: 2, type: 'turn.done', data: {} });
  app.sse.emit({ seq: 3, type: 'rewound', data: { turn_text: 'delete the staging database', prompt: 'delete the staging database' } });
  await app.settle();
  assert.equal(app.el('input').value, '');
});

// This page deletes its only conversation, and hears of it on the stream
// as well: one new conversation is started, not one for each.
test('deleting the only conversation here starts one conversation', async () => {
  let sessions = [twoSessions()[0]];
  let created = 0;
  const app = await load({
    routes: {
      ...defaultRoutes(),
      'GET /api/sessions': () => sessions,
      'DELETE /api/sessions/sess-1': () => {
        sessions = [];
        app.sse.emit({ type: 'session.deleted', data: { session: 'sess-1' } });
        return { status: 204 };
      },
      // Slow, so the two paths that could start one overlap.
      'POST /api/sessions': async () => {
        created++;
        const made = { id: `new-${created}`, title: '', agent: 'general-purpose', workspace: '/w1' };
        await new Promise((r) => setTimeout(r, 100));
        sessions = [made];
        return made;
      },
    },
  });
  const answered = app.deleteSessionConfirm({ id: 'sess-1', title: 'one' });
  await app.settle();
  app.el('prompt-ok').click();
  await answered;
  await app.wait(400);
  await app.settle();
  assert.equal(created, 1, `conversations started: ${created}`);
  assert.equal(app.state.sessionID, 'new-1');
});
