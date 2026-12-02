'use strict';

// The terminal panels' right-click menu and copy and paste keys, as the
// third review of v0.185.0 found them: a menu closed by its own button or
// by the panel hiding leaves nothing behind, and another Latin layout's
// keys are not taken for copy or paste by where they sit.

const test = require('node:test');
const assert = require('node:assert/strict');

const { load, settle } = require('./harness');

const settingsWith = (extra) => ({
  'GET /api/settings': {
    auto_compact_enabled: true, show_tps: true, auto_delegate: false,
    auto_delegate_agent: '', auto_delegate_match: [], smart_agent: false,
    skip_permissions: false, permission_rules: {}, can_edit_permissions: true,
    ...extra,
  },
  'GET /api/ssh': [],
  'POST /api/sessions/*/ssh/*/input': {},
  'POST /api/sessions/*/ssh/*/size': {},
  'POST /api/sessions/*/ssh/*/answer': {},
  'POST /api/sessions/*/ssh/*/hold': {},
  'POST /api/sessions/*/ssh/connect': { terminal: 't1' },
});

const term = (extra) => ({
  id: 't1', epoch: 'e1', spec: 'devbox', target: 'me@10.0.0.5:22', state: 'connected',
  shell: 'bash', integrated: true, running: false, alt: false, held: false, opener: 'model',
  cols: 80, rows: 24, scroll_first: 0, scroll_next: 0, ...extra,
});

const sshStream = (app) => app.streams.filter((s) => !s.closed && s.url.includes('/ssh/stream')).pop();
const frame = (stream, kind, data) => stream.onmessage({ data: JSON.stringify({ kind, data }) });

function clipboard(start = '', token = 'tok') {
  const clip = { text: start, writes: [], reads: 0, selection: null };
  clip.globals = {
    lcClipboardToken: token,
    lcClipboardRead: async (t) => {
      if (t !== 'tok') throw new Error('refused');
      clip.reads += 1;
      return clip.text;
    },
    lcClipboardWrite: async (t, text) => {
      if (t !== 'tok') throw new Error('refused');
      clip.writes.push(text);
      clip.text = text;
    },
    getSelection: () => clip.selection || { isCollapsed: true, toString: () => '' },
  };
  clip.select = (node, text) => {
    clip.selection = { isCollapsed: false, anchorNode: node, focusNode: node, toString: () => text };
  };
  return clip;
}

async function withTerminal(extra = {}, opts = {}) {
  const app = await load({ routes: settingsWith({ ssh: true }), ...opts });
  const first = sshStream(app);
  frame(first, 'state', { enabled: true, terminals: [term(extra)], wants: 0 });
  await settle();
  return app;
}

// From the third review of v0.185.0: clicking Paste or Copy in the right-click menu closes the menu
// without removing its document/window listeners, and the orphaned capture
// keydown listener swallows the next Escape key before it reaches the shell.
test('clicking Paste in the right-click menu removes its listeners and does not swallow the next Escape', async () => {
  const clip = clipboard('echo hi');
  const app = await withTerminal({}, { globals: clip.globals });

  const keydownBefore = (app.doc.listeners.get('keydown') || []).length;
  const mousedownBefore = (app.doc.listeners.get('mousedown') || []).length;

  // Open right-click menu and click Paste.
  app.el('ssh-term').fire('contextmenu', { clientX: 20, clientY: 30 });
  const menu = app.doc.body.querySelector('.term-menu');
  const pasteBtn = menu.querySelectorAll('.term-menu-item')[1];
  // Simulate the real mouse sequence: mousedown inside menu, then click.
  app.doc.fire('mousedown', { target: pasteBtn });
  pasteBtn.click();
  await settle();

  assert.equal(app.doc.body.querySelector('.term-menu'), null, 'menu should be closed');
  assert.equal(app.doc.activeElement, app.el('ssh-input'), 'focus should be back in terminal input');

  // Listeners attached by openMenu must be cleaned up when closed via click.
  const keydownAfter = (app.doc.listeners.get('keydown') || []).length;
  const mousedownAfter = (app.doc.listeners.get('mousedown') || []).length;
  assert.equal(keydownAfter, keydownBefore, `leaked ${keydownAfter - keydownBefore} document keydown listener(s)`);
  assert.equal(mousedownAfter, mousedownBefore, `leaked ${mousedownAfter - mousedownBefore} document mousedown listener(s)`);
});

test('Escape after clicking Paste in the right-click menu still reaches the terminal shell', async () => {
  const clip = clipboard('echo hi');
  const app = await withTerminal({}, { globals: clip.globals });

  // Open right-click menu, mousedown on Paste (inside menu), then click Paste.
  app.el('ssh-term').fire('contextmenu', { clientX: 20, clientY: 30 });
  const pasteBtn = app.doc.body.querySelector('.term-menu').querySelectorAll('.term-menu-item')[1];
  app.doc.fire('mousedown', { target: pasteBtn });
  pasteBtn.click();
  await settle();

  // In a real browser, capture-phase document listeners run BEFORE the target
  // (ssh-input). Run the capture listeners on document first; if any calls
  // stopPropagation(), the event never reaches ssh-input.
  let stopped = false;
  const escCapture = app.doc.fire('keydown', {
    key: 'Escape',
    target: app.el('ssh-input'),
    stopPropagation() { stopped = true; },
  });
  if (!stopped) {
    app.el('ssh-input').fire('keydown', { key: 'Escape', stopPropagation() {} });
  }
  await settle();

  const sent = app.callsTo('POST', /\/ssh\/t1\/input$/).map((c) => c.body);
  assert.equal(stopped, false, 'orphaned menu Escape capture listener stopped propagation');
  assert.equal(escCapture.defaultPrevented, false, 'orphaned menu Escape listener called preventDefault');
  assert.deepEqual(sent, [
    { paste: 'echo hi' },
    { key: { key: 'Escape', ctrl: false, alt: false, shift: false } },
  ]);
});

// From the third review of v0.185.0: hiding the panel (or switching SSH off) while the right-click menu
// is open leaves the menu open on document.body.
test('hiding the terminal panel closes an open right-click menu', async () => {
  const clip = clipboard('echo hi');
  const app = await withTerminal({}, { globals: clip.globals });

  app.el('ssh-term').fire('contextmenu', { clientX: 20, clientY: 30 });
  assert.ok(app.doc.body.querySelector('.term-menu'), 'menu opened');

  // Turn SSH off and re-render the panel.
  app.internals.app.ssh = false;
  app.internals.renderSSHPanel();
  assert.equal(app.el('ssh-panel').hidden, true);
  assert.equal(!!app.doc.body.querySelector('.term-menu'), false, 'right-click menu stayed open after panel was hidden');
});

// From the third review of v0.185.0: keyAction checks e.code === 'KeyC' / 'KeyV' unconditionally, even
// when e.key is a different Latin letter (e.g. Dvorak: KeyV -> 'k', KeyC -> 'j').
test('Dvorak Cmd+K (code KeyV) is not hijacked as paste into the shell', async () => {
  const clip = clipboard('rm -rf /tmp/oops');
  const app = await withTerminal({}, { globals: clip.globals });
  const { keyAction } = app.internals;

  assert.deepEqual(
    JSON.parse(JSON.stringify(keyAction({ key: 'k', code: 'KeyV', metaKey: true }, true, false))),
    { kind: 'pass' },
    'Dvorak Cmd+K (code KeyV) must pass to the window, not trigger paste',
  );
});

test('Dvorak Ctrl+J with a selection (code KeyC) reaches the shell instead of copying', async () => {
  const app = await withTerminal();
  const { keyAction } = app.internals;

  assert.deepEqual(
    JSON.parse(JSON.stringify(keyAction({ key: 'j', code: 'KeyC', ctrlKey: true }, false, true))),
    { kind: 'key', key: { key: 'j', ctrl: true, alt: false, shift: false } },
    'Dvorak Ctrl+J (code KeyC) must reach the shell, not copy',
  );
});

test('Dvorak Ctrl+Shift+K (code KeyV) reaches the shell instead of pasting', async () => {
  const app = await withTerminal();
  const { keyAction } = app.internals;

  assert.deepEqual(
    JSON.parse(JSON.stringify(keyAction({ key: 'K', code: 'KeyV', ctrlKey: true, shiftKey: true }, false, false))),
    { kind: 'key', key: { key: 'K', ctrl: true, alt: false, shift: true } },
    'Dvorak Ctrl+Shift+K (code KeyV) must reach the shell, not paste',
  );
});
