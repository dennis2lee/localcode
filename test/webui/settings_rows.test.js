'use strict';

// The settings window, one row per switch.
//
// The window used to give each switch a section of its own: a heading, a
// label wrapping over two lines, and a note that said "On." or "Off." and
// then explained. Five of them on one tab read as a wall of text. Now a
// switch is one row of one shape, the rows of a group sit in one box, and
// a note says only what the switch cannot. These hold the window to that
// shape, read from the shipped index.html and style.css, so a switch added
// later in the old shape fails here by name.

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const { load, defaultRoutes } = require('./harness');

const STATIC_DIR = path.join(__dirname, '..', '..', 'internal', 'daemon', 'static');

function settingsMarkup() {
  const html = fs.readFileSync(path.join(STATIC_DIR, 'index.html'), 'utf8');
  const start = html.indexOf('<div id="settings-modal">');
  assert.ok(start >= 0, 'index.html has no settings modal');
  const end = html.indexOf('<div id="effort-modal">', start);
  assert.ok(end > start, 'cannot find the end of the settings modal');
  // Comments out, keeping the offsets: a comment may name a class.
  return html.slice(start, end).replace(/<!--[\s\S]*?-->/g, (c) => ' '.repeat(c.length));
}

const VOID = new Set(['area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input', 'link', 'meta', 'source', 'track', 'wbr']);

// elementsOf reads the markup into elements that know their parent, their
// ancestors and their text, which is all these tests need of a tree. It
// insists that every element is closed by its own tag, so markup that
// would nest differently in a browser fails here rather than passing on a
// tree no browser builds.
function elementsOf(markup) {
  const elements = [];
  const stack = [];
  const tag = /<(\/?)([a-zA-Z][a-zA-Z0-9-]*)\b([^>]*)>/g;
  let m;
  while ((m = tag.exec(markup)) !== null) {
    const [, closing, rawName, attrText] = m;
    const name = rawName.toLowerCase();
    if (closing) {
      const open = stack.pop();
      assert.ok(open && open.tag === name, `</${name}> closes <${open ? open.tag : 'nothing'}> at ${m.index}`);
      open.text = markup.slice(open.innerStart, m.index).replace(/<[^>]*>/g, '').replace(/\s+/g, ' ').trim();
      continue;
    }
    const attrs = {};
    for (const a of attrText.matchAll(/([a-zA-Z_:][-a-zA-Z0-9_:.]*)(?:\s*=\s*"([^"]*)")?/g)) {
      attrs[a[1].toLowerCase()] = a[2] === undefined ? '' : a[2];
    }
    const el = {
      tag: name,
      attrs,
      classes: (attrs.class || '').split(/\s+/).filter(Boolean),
      parent: stack[stack.length - 1] || null,
      ancestors: [...stack],
      innerStart: tag.lastIndex,
      text: '',
    };
    elements.push(el);
    if (!VOID.has(name)) stack.push(el);
  }
  assert.equal(stack.length, 0, `unclosed in the settings window: ${stack.map((e) => e.tag).join(', ')}`);
  return elements;
}

const inside = (el, box) => el.ancestors.includes(box);
const byId = (els, id) => els.find((e) => e.attrs.id === id);

test('every switch in the window is one row: a name, one line, and the switch on the right', () => {
  const els = elementsOf(settingsMarkup());
  const switches = els.filter((e) => e.tag === 'input' && e.attrs.type === 'checkbox');
  assert.equal(switches.length, 13, `expected the thirteen switches, found ${switches.length}`);
  for (const box of switches) {
    const id = box.attrs.id;
    const row = box.parent;
    assert.ok(row && row.classes.includes('setting-row'), `${id} is not directly inside a .setting-row`);
    assert.ok(box.classes.includes('setting-switch'), `${id} is not drawn as a switch (.setting-switch)`);
    assert.equal(box.attrs.role, 'switch', `${id} is not announced as a switch`);
    const children = els.filter((e) => e.parent === row);
    assert.equal(children[children.length - 1], box, `${id} is not the last thing in its row, so it is not on the right`);
    // One row, one switch.
    assert.deepEqual(switches.filter((s) => inside(s, row)), [box], `the row of ${id} holds another switch`);

    const names = els.filter((e) => inside(e, row) && e.tag === 'label' && e.classes.includes('setting-name'));
    assert.equal(names.length, 1, `the row of ${id} has ${names.length} names`);
    assert.equal(names[0].attrs.for, id, `the name in the row of ${id} labels ${names[0].attrs.for}`);
    assert.ok(names[0].text.length > 0 && names[0].text.length <= 30, `"${names[0].text}" is a sentence, not a name`);

    const descs = els.filter((e) => inside(e, row) && e.classes.includes('setting-desc'));
    assert.equal(descs.length, 1, `the row of ${id} has ${descs.length} lines under its name`);
    const desc = descs[0].text;
    assert.ok(desc.length > 0 && desc.length <= 100, `the line under ${id} is ${desc.length} characters, not one short line: ${desc}`);
    assert.doesNotMatch(desc, /^Let the model\b/, `the line under ${id} keeps the preamble: ${desc}`);
    assert.doesNotMatch(desc, /[\u2013\u2014]/, `an em dash or en dash under ${id}`);
  }
  // And the row shape is only for switches: a row with no switch is a
  // section in a row's clothes.
  for (const row of els.filter((e) => e.classes.includes('setting-row'))) {
    assert.equal(switches.filter((s) => s.parent === row).length, 1, `a .setting-row (${row.attrs.id || 'no id'}) holds no switch`);
  }
});

test('the rows of a group sit in one box, under the group\'s heading, in the tab it belongs to', () => {
  const els = elementsOf(settingsMarkup());
  const want = {
    'settings-panel-tools': [
      ['Panels beside the conversation', ['browser-checkbox', 'browser-restore-checkbox', 'ssh-checkbox', 'ssh-restore-checkbox', 'powershell-checkbox', 'rdp-checkbox', 'apps-checkbox']],
      ['Other agents and commands', ['orchestrate-checkbox', 'model-invocable-checkbox']],
      // Two picks and no switch.
      ['Translate', []],
    ],
    'settings-panel-behavior': [
      ['Every model', ['smart-agent-checkbox', 'repeat-limit-checkbox', 'fold-thinking-checkbox']],
      ['Muse models only', ['keep-going-checkbox']],
    ],
  };
  for (const [panelId, groups] of Object.entries(want)) {
    const panel = byId(els, panelId);
    assert.ok(panel, `no ${panelId}`);
    const got = [];
    let current = null;
    for (const e of els.filter((x) => inside(x, panel))) {
      if (e.tag === 'h4' && e.classes.includes('settings-group')) {
        current = [e.text, []];
        got.push(current);
      } else if (e.tag === 'input' && e.attrs.type === 'checkbox') {
        assert.ok(current, `${e.attrs.id} comes before any group heading in ${panelId}`);
        current[1].push(e.attrs.id);
        const list = e.ancestors.find((a) => a.classes.includes('setting-list'));
        assert.ok(list && list.parent === panel, `${e.attrs.id} is not in a group's box`);
      }
    }
    assert.deepEqual(got, groups, `${panelId} is not grouped as decided`);
  }
  // The rows of one group share one box.
  for (const [a, b] of [['browser-checkbox', 'ssh-checkbox'], ['browser-checkbox', 'browser-restore-checkbox'], ['ssh-checkbox', 'ssh-restore-checkbox'], ['ssh-checkbox', 'powershell-checkbox'], ['rdp-checkbox', 'apps-checkbox'], ['orchestrate-checkbox', 'model-invocable-checkbox'],
    ['smart-agent-checkbox', 'repeat-limit-checkbox'], ['smart-agent-checkbox', 'fold-thinking-checkbox']]) {
    const listOf = (id) => byId(els, id).ancestors.find((x) => x.classes.includes('setting-list'));
    assert.equal(listOf(a), listOf(b), `${a} and ${b} are in one group and two boxes`);
  }
  // The browser row is still the element shown only in the desktop
  // window, and the SSH row still carries its id.
  assert.ok(byId(els, 'browser-settings').classes.includes('setting-row'));
  assert.ok('hidden' in byId(els, 'browser-settings').attrs, 'the browser row is shown outside the desktop window');
  assert.ok(inside(byId(els, 'browser-import-btn'), byId(els, 'browser-settings')));
  assert.ok(inside(byId(els, 'ssh-live'), byId(els, 'ssh-settings')));
  // The muse note is said once, under its heading and above the box.
  const muse = byId(els, 'muse-note');
  assert.equal(muse.parent, byId(els, 'settings-panel-behavior'));
  // How SSH asks is fixed, so it is markup in the row, not a note.
  const more = els.find((e) => e.tag === 'details' && inside(e, byId(els, 'ssh-settings')));
  assert.ok(more && more.classes.includes('setting-more'), 'the SSH row has no "How it asks"');
  assert.match(more.text, /^How it asks /);
  assert.match(more.text, /"ssh_connect" for hosts, "ssh" for commands, "ssh_input" for typing/);
  assert.match(more.text, /Turning it off closes every connection\./);
});

test('the Appearance tab sets all seven pickers in two columns, faces then sizes', () => {
  const els = elementsOf(settingsMarkup());
  const panel = byId(els, 'settings-panel-appearance');
  assert.ok(panel, 'no Appearance panel');
  const want = [
    ['Faces', [['typo-doc-select', 'Reading'], ['typo-ui-select', 'Interface'], ['typo-mono-select', 'Monospace']]],
    ['Text size', [['typo-size-select', 'Overall'], ['typo-size-read-select', 'Reading'],
      ['typo-size-ui-select', 'Interface'], ['typo-size-code-select', 'Code']]],
  ];
  const selects = els.filter((e) => e.tag === 'select' && inside(e, panel));
  assert.equal(selects.length, 7, `the Appearance tab has ${selects.length} pickers`);

  const got = [];
  for (const e of els.filter((x) => inside(x, panel))) {
    if (e.tag === 'h4' && e.classes.includes('settings-group')) got.push([e.text, []]);
    if (e.tag !== 'select') continue;
    const id = e.attrs.id;
    const grid = e.ancestors.find((a) => a.classes.includes('setting-grid'));
    assert.ok(grid && grid.parent === panel, `${id} is not in the Appearance grid`);
    // Two columns: the text, then the control holding the picker.
    const control = e.parent;
    assert.ok(control.classes.includes('setting-control'), `${id} is not in a .setting-control`);
    const row = control.parent;
    assert.ok(row.classes.includes('setting-pick'), `${id} is not in a .setting-pick row`);
    const cells = els.filter((x) => x.parent === row);
    assert.equal(cells.length, 2, `the row of ${id} is not two columns`);
    assert.ok(cells[0].classes.includes('setting-text'), `the left column of ${id} is not its text`);
    assert.equal(cells[1], control, `the right column of ${id} is not its picker`);
    const label = els.find((x) => inside(x, cells[0]) && x.tag === 'label');
    assert.equal(label.attrs.for, id);
    const desc = els.find((x) => inside(x, cells[0]) && x.classes.includes('setting-desc'));
    assert.ok(desc && desc.text, `${id} has no line under its label`);
    got[got.length - 1][1].push([id, label.text]);
  }
  assert.deepEqual(got, want);

  // A typed font name stays under its own picker, hidden until asked for.
  for (const role of ['doc', 'ui', 'mono']) {
    const custom = byId(els, `typo-${role}-custom`);
    assert.equal(custom.parent, byId(els, `typo-${role}-select`).parent, `typo-${role}-custom is not under its picker`);
    assert.ok('hidden' in custom.attrs, `typo-${role}-custom is shown before a font is named`);
  }
  // The note on the trims is last, below both groups.
  const note = byId(els, 'typo-note');
  assert.equal(note.parent, panel);
  assert.equal(els.filter((x) => inside(x, panel)).filter((x) => x.parent === panel).pop(), note, 'typo-note is not at the bottom');
});

test('an empty note takes no space, and the script never hides one by its flag', () => {
  const css = fs.readFileSync(path.join(STATIC_DIR, 'style.css'), 'utf8');
  assert.match(css, /#settings-modal\s+\.note:empty\s*\{[^}]*display:\s*none\s*;?[^}]*\}/,
    'no #settings-modal .note:empty { display: none } rule, so an empty note leaves a gap under its switch');
  const js = fs.readFileSync(path.join(STATIC_DIR, 'js', 'settings.js'), 'utf8');
  assert.doesNotMatch(js, /[nN]ote(El)?\.hidden\s*=/, 'settings.js hides a note by its hidden flag; empty it instead');
  // The warnings keep theirs: hidden whenever there is nothing wrong.
  assert.match(js, /smartAgentWarnEl\.hidden = !warning/);
});

test('the switch is drawn from the checkbox with CSS only, and can be seen to have focus', () => {
  const css = fs.readFileSync(path.join(STATIC_DIR, 'style.css'), 'utf8');
  const rule = (sel) => {
    const m = new RegExp(`${sel.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\s*\\{([^}]*)\\}`).exec(css);
    assert.ok(m, `no ${sel} rule`);
    return m[1];
  };
  assert.match(rule('#settings-modal .setting-switch'), /(^|[;\s])appearance:\s*none/);
  assert.match(rule('#settings-modal .setting-switch:checked'), /var\(--interactive\)/, 'a checked switch is not in the accent colour');
  assert.match(rule('#settings-modal .setting-switch:focus-visible'), /outline:\s*[^;]+;/, 'the switch shows no focus ring');
  assert.match(rule('#settings-modal .setting-switch:disabled'), /opacity:/, 'a disabled switch looks like one that works');
});

// Every note under a switch, by the setting it is under.
const NOTES = ['smart-agent-note', 'browser-note', 'browser-restore-note', 'ssh-note', 'ssh-restore-note', 'powershell-note', 'orchestrate-note', 'model-invocable-note', 'fold-thinking-note', 'apps-note'];

test('with every switch off, no note under one says anything', async () => {
  const off = {
    smart_agent: false, browser: false, ssh: false, powershell: false, powershell_available: true, orchestrate: false, model_invocable: false,
    model_commands: ['/compact'], repeat_limit: 0, keep_going: false, fold_thinking: false,
  };
  const app = await load({ globals: { lcGUI: true }, routes: { 'GET /api/settings': off } });
  app.el('settings-btn').click();
  await app.settle();
  for (const id of NOTES) assert.equal(app.el(id).textContent, '', `${id} says something the switch already shows`);
});

test('with every switch on, no note repeats the state', async () => {
  const on = {
    smart_agent: true, browser: true, ssh: true, powershell: true, powershell_available: true, orchestrate: true, model_invocable: true,
    model_commands: ['/compact'], orchestrate_roster: ['explore'], repeat_limit: 3, keep_going: true, fold_thinking: true,
  };
  const app = await load({ globals: { lcGUI: true }, routes: { 'GET /api/settings': on } });
  app.el('settings-btn').click();
  await app.settle();
  for (const id of NOTES) assert.doesNotMatch(app.el(id).textContent, /^(On|Off)\b/, `${id} repeats the state: ${app.el(id).textContent}`);
  // And what each that speaks says instead.
  assert.equal(app.el('smart-agent-note').textContent, 'Turn log in ~/.localcode/trace.');
  assert.match(app.el('browser-note').textContent, /~\/\.localcode\/browser/);
  assert.equal(app.el('ssh-note').textContent, '');
  assert.equal(app.el('powershell-note').textContent, '');
  assert.equal(app.el('fold-thinking-note').textContent, '');
});

// The PowerShell row: the SSH row's shape, shown only where the daemon
// has PowerShell (Windows), since the panel it turns on is never drawn
// anywhere else.
const withPowerShell = (extra, routes = {}) => load({
  globals: { lcGUI: true },
  routes: {
    'GET /api/settings': { ...defaultRoutes()['GET /api/settings'], ...extra },
    'GET /api/ssh': [],
    'GET /api/powershell': [],
    ...routes,
  },
});

function announce(app, data) {
  const stream = app.streams.find((s) => !s.closed && /\/events(\?|$)/.test(s.url));
  stream.emit({ type: 'settings.changed', data });
}

test('the PowerShell row is shown only where the daemon has PowerShell', async () => {
  for (const [what, extra, hidden] of [
    ['no PowerShell (macOS, Linux)', { powershell: false, powershell_available: false }, true],
    ['a daemon that does not say', { powershell: true }, true],
    ['Windows', { powershell: false, powershell_available: true }, false],
  ]) {
    const app = await withPowerShell(extra);
    app.el('settings-btn').click();
    await app.settle();
    assert.equal(app.el('powershell-settings').hidden, hidden, what);
  }
  // How it asks is fixed, so it is markup in the row, as it is for SSH.
  const els = elementsOf(settingsMarkup());
  const row = byId(els, 'powershell-settings');
  assert.ok('hidden' in row.attrs, 'the PowerShell row is shown before the daemon says it has PowerShell');
  const name = els.find((e) => e.tag === 'label' && inside(e, row));
  assert.equal(name.text, 'PowerShell');
  assert.equal(els.find((e) => e.classes.includes('setting-desc') && inside(e, row)).text, 'PowerShell on this computer, in the PowerShell panel');
  const more = els.find((e) => e.tag === 'details' && inside(e, row));
  assert.ok(more && more.classes.includes('setting-more'), 'the PowerShell row has no "How it asks"');
  assert.match(more.text, /^How it asks /);
  assert.match(more.text, /\(rule key powershell\)/);
  assert.match(more.text, /An allow rule does not skip the question for a command/);
  assert.match(more.text, /\(powershell_input\)/);
  assert.match(more.text, /Turning it off closes every PowerShell terminal\./);
  assert.ok(inside(byId(els, 'powershell-live'), row));
});

test('the PowerShell switch posts its setting, draws the panel, and keeps a warning that it was not saved', async () => {
  const app = await withPowerShell({ powershell: false, powershell_available: true }, {
    'POST /api/settings/powershell': (body) => ({ powershell: body.enabled, applied: true, persisted: false, error: 'config.json is read-only' }),
  });
  app.el('settings-btn').click();
  await app.settle();
  assert.equal(app.el('ps-panel').hidden, true);
  const box = app.el('powershell-checkbox');
  const warn = app.el('powershell-warn');
  box.checked = true;
  box.fire('change');
  await app.settle();
  assert.deepEqual(app.callsTo('POST', '/api/settings/powershell').map((c) => c.body.enabled), [true]);
  assert.equal(app.app.powershell, true);
  assert.equal(app.el('ps-panel').hidden, false, 'the switch did not draw the panel');
  assert.match(warn.textContent, /Applied, but not saved to config\.json/);
  assert.ok(warn.textContent.includes('config.json is read-only'));
  assert.equal(warn.hidden, false);
  assert.equal(box.disabled, false);

  // Another switch's redraw, and the daemon's announcement of this one,
  // leave it.
  announce(app, { powershell: true, orchestrate: true });
  await app.settle();
  assert.equal(app.el('orchestrate-checkbox').checked, true, 'the announcement did not reach the settings window');
  assert.match(warn.textContent, /Applied, but not saved/);

  // Moved somewhere else ("/powershell off", another window): the warning
  // is about a value the switch no longer has, and the panel goes.
  announce(app, { powershell: false });
  await app.settle();
  assert.equal(box.checked, false);
  assert.equal(warn.textContent, '');
  assert.equal(warn.hidden, true);
  assert.equal(app.el('ps-panel').hidden, true);
});

test('a PowerShell switch the daemon refuses goes back, and says so', async () => {
  const app = await withPowerShell({ powershell: false, powershell_available: true }, {
    'POST /api/settings/powershell': { status: 400, body: 'invalid request body' },
  });
  app.el('settings-btn').click();
  await app.settle();
  const box = app.el('powershell-checkbox');
  box.checked = true;
  box.fire('change');
  await app.settle();
  assert.equal(box.checked, false);
  assert.equal(app.app.powershell, false);
  assert.match(app.el('powershell-note').textContent, /^Not changed: /);
  assert.equal(app.el('ps-panel').hidden, true);
});

test('the PowerShell row lists every PowerShell open now, and closes one', async () => {
  let open = [{ session: 'sess-1', title: 'first session', id: 'p1', target: '', state: 'connected' }];
  const app = await withPowerShell({ powershell: true, powershell_available: true }, {
    'GET /api/powershell': () => open,
    'DELETE /api/sessions/*/powershell/*': () => { open = []; return { status: 204 }; },
  });
  app.el('settings-btn').click();
  await app.settle();
  const rows = () => app.el('powershell-live').children.map((r) => r.textContent);
  assert.deepEqual(rows(), ['PowerShell (p1) in first sessionClose']);
  app.el('powershell-live').children[0].querySelectorAll('button')[0].click();
  await app.settle();
  assert.deepEqual(app.callsTo('DELETE', /\/powershell\//).map((c) => c.path), ['/api/sessions/sess-1/powershell/p1']);
  assert.deepEqual(rows(), ['No PowerShell is open.']);
  // The SSH row lists SSH connections, not these.
  assert.equal(app.callsTo('DELETE', /\/ssh\//).length, 0);
});

// Restoring SSH after a restart: a row of its own under SSH, on unless the
// daemon says it is off, and drawn as the other switches are.
test('the SSH restore switch is on by default, posts its setting, and follows a change made elsewhere', async () => {
  const els = elementsOf(settingsMarkup());
  const row = byId(els, 'ssh-restore-settings');
  assert.ok(row && row.classes.includes('setting-row'));
  assert.equal(els.find((e) => e.tag === 'label' && inside(e, row)).text, 'Restore SSH after a restart');
  const more = els.find((e) => e.tag === 'details' && inside(e, row));
  assert.match(more.text, /^What comes back /);
  assert.match(more.text, /a new shell/);
  assert.match(more.text, /checked against the permission rules and ~\/\.ssh\/config again, without asking/);

  // A daemon that does not say is one where it is on.
  let app = await withPowerShell({ ssh: true }, {});
  app.el('settings-btn').click();
  await app.settle();
  assert.equal(app.el('ssh-restore-checkbox').checked, true);

  app = await withPowerShell({ ssh: true, ssh_restore: true }, {
    'POST /api/settings/ssh-restore': (body) => ({ ssh_restore: body.enabled, applied: true, persisted: false, error: 'config.json is read-only' }),
  });
  app.el('settings-btn').click();
  await app.settle();
  const box = app.el('ssh-restore-checkbox');
  const warn = app.el('ssh-restore-warn');
  box.checked = false;
  box.fire('change');
  await app.settle();
  assert.deepEqual(app.callsTo('POST', '/api/settings/ssh-restore').map((c) => c.body.enabled), [false]);
  assert.equal(app.app.sshRestore, false);
  assert.match(warn.textContent, /Applied, but not saved to config\.json/);
  assert.equal(warn.hidden, false);
  assert.equal(box.disabled, false);
  // Turning SSH itself on or off leaves it.
  assert.equal(app.app.ssh, true);

  // "/ssh restore on" in another window: the switch follows, and the
  // warning about this page's save goes.
  announce(app, { ssh_restore: true });
  await app.settle();
  assert.equal(box.checked, true);
  assert.equal(warn.textContent, '');
  assert.equal(warn.hidden, true);
});

test('an SSH restore switch the daemon refuses goes back, and says so', async () => {
  const app = await withPowerShell({ ssh: true, ssh_restore: true }, {
    'POST /api/settings/ssh-restore': { status: 400, body: 'invalid request body' },
  });
  app.el('settings-btn').click();
  await app.settle();
  const box = app.el('ssh-restore-checkbox');
  box.checked = false;
  box.fire('change');
  await app.settle();
  assert.equal(box.checked, true);
  assert.equal(app.app.sshRestore, true);
  assert.match(app.el('ssh-restore-note').textContent, /^Not changed: /);
});

// Opening the browser's tabs again after a restart: a row of its own under
// Browser, shown where that row is (the desktop window), on unless the
// daemon says it is off.
test('the browser restore switch is shown with the browser row, posts its setting, and follows a change made elsewhere', async () => {
  const els = elementsOf(settingsMarkup());
  const row = byId(els, 'browser-restore-settings');
  assert.ok(row && row.classes.includes('setting-row'));
  assert.ok('hidden' in row.attrs, 'shown before the page knows it is the desktop window');
  assert.equal(els.find((e) => e.tag === 'label' && inside(e, row)).text, 'Restore tabs after a restart');
  const more = els.find((e) => e.tag === 'details' && inside(e, row));
  assert.match(more.text, /^What comes back /);
  assert.match(more.text, /deny rule for "browser"/);

  // Outside the desktop window there is no browser panel, and no row.
  let app = await load({ routes: { 'GET /api/settings': { ...defaultRoutes()['GET /api/settings'], browser: true } } });
  app.el('settings-btn').click();
  await app.settle();
  assert.equal(app.el('browser-restore-settings').hidden, true);

  app = await withPowerShell({ browser: true, browser_restore: true }, {
    'POST /api/settings/browser-restore': (body) => ({ browser_restore: body.enabled, applied: true, persisted: false, error: 'config.json is read-only' }),
  });
  app.el('settings-btn').click();
  await app.settle();
  assert.equal(app.el('browser-restore-settings').hidden, false);
  const box = app.el('browser-restore-checkbox');
  assert.equal(box.checked, true);
  box.checked = false;
  box.fire('change');
  await app.settle();
  assert.deepEqual(app.callsTo('POST', '/api/settings/browser-restore').map((c) => c.body.enabled), [false]);
  assert.equal(app.app.browserRestore, false);
  const warn = app.el('browser-restore-warn');
  assert.match(warn.textContent, /Applied, but not saved to config\.json/);
  announce(app, { browser_restore: true });
  await app.settle();
  assert.equal(box.checked, true);
  assert.equal(warn.hidden, true);
});

test('a browser restore switch the daemon refuses goes back, and says so', async () => {
  const app = await withPowerShell({ browser: true, browser_restore: true }, {
    'POST /api/settings/browser-restore': { status: 400, body: 'invalid request body' },
  });
  app.el('settings-btn').click();
  await app.settle();
  const box = app.el('browser-restore-checkbox');
  box.checked = false;
  box.fire('change');
  await app.settle();
  assert.equal(box.checked, true);
  assert.match(app.el('browser-restore-note').textContent, /^Not changed: /);
});

// Apps on this computer: the SSH row's shape, drawn where the daemon can
// reach this computer's windows, and where the computer has apps at all
// (Windows, macOS: apps_supported) also where it cannot just now, with the
// reason, since that is something a person can change. Anywhere else there
// are no windows to reach and no row.
test('the apps row is shown where the daemon reaches windows, and where it could says why it cannot', async () => {
  for (const [what, extra, hidden] of [
    ['a daemon that does not say', { apps: false }, true],
    ['Linux', { apps: false, apps_available: false, apps_reason: 'apps work on Windows and macOS only', apps_supported: false }, true],
    ['Windows, unavailable with no reason given', { apps: false, apps_available: false, apps_supported: true }, true],
    ['Windows, elevated', { apps: false, apps_available: false, apps_reason: 'localcode is running elevated', apps_supported: true }, false],
    ['macOS, not allowed yet', { apps: false, apps_available: false, apps_reason: 'macOS has not allowed Terminal to control this computer', apps_supported: true, apps_requestable: true }, false],
    ['available', { apps: false, apps_available: true, apps_supported: true }, false],
  ]) {
    const app = await withPowerShell(extra, { 'GET /api/apps': [] });
    app.el('settings-btn').click();
    await app.settle();
    assert.equal(app.el('apps-settings').hidden, hidden, what);
  }

  // Where it cannot work now: the reason in the note, the switch held
  // off, and no "How it asks" for a feature that cannot ask anything.
  let app = await withPowerShell({ apps: false, apps_available: false, apps_reason: 'localcode is running elevated', apps_supported: true });
  app.el('settings-btn').click();
  await app.settle();
  assert.equal(app.el('apps-note').textContent, 'Not available now: localcode is running elevated');
  assert.equal(app.el('apps-checkbox').disabled, true);
  assert.equal(app.el('apps-how').hidden, true);

  // On macOS before the Accessibility permission: the reason, and a
  // switch that can be turned on, since turning it on is what has macOS
  // ask for the permission.
  app = await withPowerShell({ apps: false, apps_available: false, apps_reason: 'macOS has not allowed Terminal to control this computer', apps_supported: true, apps_requestable: true });
  app.el('settings-btn').click();
  await app.settle();
  assert.equal(app.el('apps-note').textContent, 'Not available now: macOS has not allowed Terminal to control this computer');
  assert.equal(app.el('apps-checkbox').disabled, false);
  assert.equal(app.el('apps-how').hidden, true);

  app = await withPowerShell({ apps: true, apps_available: true, apps_supported: true }, {
    'GET /api/apps': [],
    'GET /api/sessions/*/apps': { available: true, apps: [] },
  });
  app.el('settings-btn').click();
  await app.settle();
  assert.equal(app.el('apps-note').textContent, '');
  assert.equal(app.el('apps-checkbox').disabled, false);
  assert.equal(app.el('apps-checkbox').checked, true);
  assert.equal(app.el('apps-how').hidden, false);

  // How it asks is fixed, so it is markup in the row.
  const els = elementsOf(settingsMarkup());
  const row = byId(els, 'apps-settings');
  assert.ok('hidden' in row.attrs, 'the apps row is shown before the daemon says it can reach windows');
  assert.equal(els.find((e) => e.tag === 'label' && inside(e, row)).text, 'Apps on this computer');
  const more = els.find((e) => e.tag === 'details' && inside(e, row));
  assert.ok(more && more.classes.includes('setting-more'), 'the apps row has no "How it asks"');
  assert.match(more.text, /^How it asks /);
  assert.match(more.text, /Only you connect a window/);
  assert.match(more.text, /Reading a connected window .* asks nothing/);
  assert.match(more.text, /\(rule key apps_input/);
  assert.match(more.text, /Allow for this session covers that window in this conversation/);
  assert.match(more.text, /Typing text and setting a value ask every time/);
  assert.match(more.text, /In File Explorer every action asks/);
  assert.match(more.text, /Hold keeps the model out of a window, reading included/);
  assert.match(more.text, /letting go of a hold is yours, as connecting is/);
  assert.match(more.text, /10 seconds after you worked in it/);
  assert.match(more.text, /Turning it off disconnects every app\./);
  assert.ok(inside(byId(els, 'apps-live'), row));
});

test('the apps switch posts its setting, draws the section, and keeps a warning that it was not saved', async () => {
  const app = await withPowerShell({ apps: false, apps_available: true, apps_supported: true }, {
    'POST /api/settings/apps': (body) => ({ apps: body.enabled, applied: true, persisted: false, error: 'config.json is read-only' }),
    'GET /api/apps': [],
    'GET /api/sessions/*/apps': { available: true, apps: [] },
  });
  app.el('settings-btn').click();
  await app.settle();
  assert.equal(app.el('apps-section').hidden, true);
  const box = app.el('apps-checkbox');
  box.checked = true;
  box.fire('change');
  await app.settle();
  assert.deepEqual(app.callsTo('POST', '/api/settings/apps').map((c) => c.body.enabled), [true]);
  assert.equal(app.app.apps, true);
  assert.equal(app.el('apps-section').hidden, false, 'the switch did not draw the Apps section');
  assert.match(app.el('apps-warn').textContent, /Applied, but not saved to config\.json/);

  // "/apps off" in another window: the switch follows, the warning goes,
  // and so does the section.
  announce(app, { apps: false });
  await app.settle();
  assert.equal(box.checked, false);
  assert.equal(app.el('apps-warn').hidden, true);
  assert.equal(app.el('apps-section').hidden, true);
});

test('an apps switch the daemon refuses goes back, and says so', async () => {
  const app = await withPowerShell({ apps: false, apps_available: true, apps_supported: true }, {
    'POST /api/settings/apps': { status: 409, body: { error: 'an app action just ran; answer again' } },
    'GET /api/apps': [],
  });
  app.el('settings-btn').click();
  await app.settle();
  const box = app.el('apps-checkbox');
  box.checked = true;
  box.fire('change');
  await app.settle();
  assert.equal(box.checked, false);
  assert.equal(app.app.apps, false);
  assert.match(app.el('apps-note').textContent, /^Not changed: .*an app action just ran/);
  assert.equal(app.el('apps-section').hidden, true);
});

test('the apps row lists every app connected now, and disconnects one', async () => {
  let open = [{ session: 'sess-1', session_title: 'first session', id: 'a1', exe: 'notepad.exe', title: 'notes.txt - Notepad' }];
  const app = await withPowerShell({ apps: true, apps_available: true, apps_supported: true }, {
    'GET /api/apps': () => open,
    'GET /api/sessions/*/apps': { available: true, apps: [] },
    'DELETE /api/sessions/*/apps/*': () => { open = []; return { status: 204 }; },
  });
  app.el('settings-btn').click();
  await app.settle();
  const rows = () => app.el('apps-live').children.map((r) => r.textContent);
  assert.deepEqual(rows(), ['notepad.exe "notes.txt - Notepad" (a1) in first sessionDisconnect']);
  app.el('apps-live').children[0].querySelectorAll('button')[0].click();
  await app.settle();
  assert.deepEqual(app.callsTo('DELETE', /\/apps\//).map((c) => c.path), ['/api/sessions/sess-1/apps/a1']);
  assert.deepEqual(rows(), ['No app is connected.']);
});

test('before the permission, the apps switch stays usable after a toggle and follows apps_requestable', async () => {
  const app = await withPowerShell({ apps: false, apps_available: false, apps_reason: 'macOS has not allowed localcode to control this computer', apps_supported: true, apps_requestable: true }, {
    'POST /api/settings/apps': (body) => ({ apps: body.enabled, applied: true, persisted: true }),
    'GET /api/apps': [],
    'GET /api/sessions/*/apps': { available: false, apps: [] },
  });
  app.el('settings-btn').click();
  await app.settle();
  const box = app.el('apps-checkbox');
  box.checked = true; box.fire('change'); await app.settle();
  box.checked = false; box.fire('change'); await app.settle();
  assert.equal(box.disabled, false, 'turned off again, the switch can no longer be turned on');
  announce(app, { apps_requestable: false });
  await app.settle();
  assert.equal(box.disabled, true, 'the switch did not follow apps_requestable');
});
