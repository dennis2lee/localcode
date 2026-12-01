'use strict';

// An orchestration fanout runs up to four units at once, each in a
// session of its own, and four of them asking to run the same line were
// four questions answered one after another with the same click. The
// daemon gives each request a key that is equal for requests that say
// and would grant the same thing. While requests identical to the one on
// screen wait behind it, the dialog offers a box that sends the same
// answer to each of them, by its own id.

const test = require('node:test');
const assert = require('node:assert/strict');

const { load } = require('./harness');

function ask(app, seq, id, alike, line, extra) {
  app.sse.emit({
    seq,
    type: 'permission.request',
    data: {
      id, tool: 'bash', description: `[background task t-${id}] run: ${line}`,
      can_always: true, rule: line, alike, ...(extra || {}),
    },
  });
}

const answered = (app) => app.callsTo('POST', /\/api\/sessions\/sess-1\/permissions\/[^/]+$/)
  .map((c) => ({ id: c.path.split('/').pop(), allow: c.body.allow, scope: c.body.scope }));
const queueIDs = (app) => [...app.state.pendingPermissionQueue].map((q) => q.id);

test('the box names the identical requests waiting and keeps the count current', async () => {
  const app = await load();
  ask(app, 1, 'p1', 'k-test', 'npm test');
  assert.equal(app.el('permission-alike').hidden, true, 'offered with nothing behind the request');

  ask(app, 2, 'p2', 'k-test', 'npm test');
  ask(app, 3, 'p3', 'k-lint', 'npm run lint');
  assert.equal(app.el('permission-alike').hidden, false);
  assert.equal(app.el('permission-alike-text').textContent, 'Give the same answer to the 1 identical request waiting');
  assert.ok(app.el('permission-text').textContent.includes('(2 more permission requests waiting)'),
    app.el('permission-text').textContent);

  ask(app, 4, 'p4', 'k-test', 'npm test');
  assert.equal(app.el('permission-alike-text').textContent, 'Give the same answer to the 2 identical requests waiting');
  assert.ok(app.el('permission-text').textContent.includes('(3 more permission requests waiting)'),
    app.el('permission-text').textContent);

  app.sse.emit({ seq: 5, type: 'permission.resolved', data: { id: 'p2', allow: true, scope: 'once' } });
  assert.equal(app.el('permission-alike-text').textContent, 'Give the same answer to the 1 identical request waiting');
});

test('checked, an answer goes to every identical request and the different one comes up', async () => {
  const app = await load();
  ask(app, 1, 'p1', 'k-test', 'npm test');
  ask(app, 2, 'p2', 'k-test', 'npm test');
  ask(app, 3, 'p3', 'k-lint', 'npm run lint');
  ask(app, 4, 'p4', 'k-test', 'npm test');

  app.el('permission-alike-check').checked = true;
  app.el('permission-allow-session').click();
  await app.settle();

  const got = answered(app).sort((a, b) => a.id.localeCompare(b.id));
  assert.deepEqual(got, [
    { id: 'p1', allow: true, scope: 'session' },
    { id: 'p2', allow: true, scope: 'session' },
    { id: 'p4', allow: true, scope: 'session' },
  ]);
  assert.equal(app.state.pendingPermissionID, 'p3');
  assert.deepEqual(queueIDs(app), []);
  assert.equal(app.el('permission-alike').hidden, true);
  assert.equal(app.el('permission-alike-check').checked, false);
});

test('unchecked, an answer goes to the request on screen only', async () => {
  const app = await load();
  ask(app, 1, 'p1', 'k-test', 'npm test');
  ask(app, 2, 'p2', 'k-test', 'npm test');

  app.el('permission-deny').click();
  await app.settle();

  assert.deepEqual(answered(app), [{ id: 'p1', allow: false, scope: 'once' }]);
  assert.equal(app.state.pendingPermissionID, 'p2');
});

test('a checked box does not carry over to the next request', async () => {
  const app = await load();
  ask(app, 1, 'p1', 'k-lint', 'npm run lint');
  ask(app, 2, 'p2', 'k-lint', 'npm run lint');
  ask(app, 3, 'p3', 'k-test', 'npm test');
  ask(app, 4, 'p4', 'k-test', 'npm test');
  ask(app, 5, 'p5', 'k-test', 'npm test');

  app.el('permission-alike-check').checked = true;
  // Answered elsewhere: the next request comes up with the box off.
  app.sse.emit({ seq: 6, type: 'permission.resolved', data: { id: 'p1', allow: true, scope: 'once' } });
  app.sse.emit({ seq: 7, type: 'permission.resolved', data: { id: 'p2', allow: true, scope: 'once' } });
  assert.equal(app.state.pendingPermissionID, 'p3');
  assert.equal(app.el('permission-alike').hidden, false);
  assert.equal(app.el('permission-alike-check').checked, false);

  app.el('permission-allow').click();
  await app.settle();
  assert.deepEqual(answered(app), [{ id: 'p3', allow: true, scope: 'once' }]);
});

test('requests from a log written before the key group with nothing', async () => {
  const app = await load();
  ask(app, 1, 'p1', undefined, 'npm test');
  ask(app, 2, 'p2', undefined, 'npm test');
  assert.equal(app.el('permission-alike').hidden, true);

  app.el('permission-alike-check').checked = true;
  app.el('permission-allow').click();
  await app.settle();
  assert.deepEqual(answered(app), [{ id: 'p1', allow: true, scope: 'once' }]);
});

test('an identical request whose answer fails comes back', async () => {
  const app = await load({
    routes: {
      'POST /api/sessions/*/permissions/*': (_body, { path }) => (path.endsWith('/p2')
        ? { status: 500, body: { error: 'daemon unreachable' } }
        : { status: 200, body: { status: 'resolved' } }),
    },
  });
  ask(app, 1, 'p1', 'k', 'npm test');
  ask(app, 2, 'p2', 'k', 'npm test');
  ask(app, 3, 'p3', 'k', 'npm test');

  app.el('permission-alike-check').checked = true;
  app.el('permission-allow').click();
  await app.settle();

  assert.equal(answered(app).length, 3);
  assert.equal(app.state.pendingPermissionID, 'p2');
  assert.deepEqual(queueIDs(app), []);
  assert.equal(app.permissionRequest.isOpen, true);
  assert.equal(app.el('input').disabled, true);
  assert.match(app.transcript(), /failed to respond to permission request/);
});

test('a boundary question sends its place answer to every identical one', async () => {
  const app = await load();
  const outside = { outside: 'write', outside_dir: '/other', workspace: '/proj' };
  ask(app, 1, 'p1', 'k-out', 'write /other/a', outside);
  ask(app, 2, 'p2', 'k-out', 'write /other/a', outside);

  app.el('permission-alike-check').checked = true;
  app.el('permission-allow-dir').click();
  await app.settle();
  const got = answered(app).sort((a, b) => a.id.localeCompare(b.id));
  assert.deepEqual(got, [
    { id: 'p1', allow: true, scope: 'outside-dir' },
    { id: 'p2', allow: true, scope: 'outside-dir' },
  ]);
});
