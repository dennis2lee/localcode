'use strict';

// A session's row shows when work last happened there (a message sent, a
// turn ended), not when it was made, and a turn that ends moves it
// without the list being read again. A session with no work yet shows
// when it was made.

const test = require('node:test');
const assert = require('node:assert/strict');

const { load, defaultRoutes } = require('./harness');

const shown = (iso) => new Date(iso).toLocaleString();

function rowMeta(app) {
  const m = app.el('session-list').innerHTML.match(/class="meta">([^<]*)<\/div>/);
  return m && m[1];
}

test('the row shows the last activity, and a turn ending moves it', async () => {
  const created = '2026-01-02T03:04:05Z';
  const active = '2026-03-04T05:06:07Z';
  const sessions = defaultRoutes()['GET /api/sessions'].map((s) => ({ ...s, created_at: created, last_active_at: active }));
  const app = await load({ routes: { 'GET /api/sessions': sessions } });
  assert.equal(rowMeta(app), shown(active), 'the row does not show the last activity');
  assert.match(app.el('session-list').innerHTML, /title="last activity [^"]*\ncreated /);

  const later = '2026-05-06T07:08:09Z';
  app.sse.emit({ seq: 1, type: 'session.activity', data: { session: 'sess-1', busy: true } });
  app.sse.emit({ seq: 2, type: 'session.activity', data: { session: 'sess-1', busy: false, last_active_at: later } });
  assert.equal(rowMeta(app), shown(later), 'the time did not follow the turn');
});

test('a session with no work yet shows when it was made', async () => {
  const app = await load();
  assert.equal(rowMeta(app), shown('2026-01-02T03:04:05Z'));
});
