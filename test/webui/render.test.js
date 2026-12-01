'use strict';

// The sidebars and the status line, which are the parts of the page that
// render values coming straight off the wire.

const test = require('node:test');
const assert = require('node:assert/strict');

const { load } = require('./harness');

const XSS = '<img src=x onerror="alert(1)">';

// Regression, B5. renderTasks used to build its rows with an innerHTML
// template string, splicing t.agent and t.status — both taken verbatim from
// task.spawned / task.status SSE payloads, i.e. from a subagent name the
// model itself chooses — into markup unescaped. It was the one listing in the
// file that did.
test('a task whose agent name contains markup renders as text, not as an element', async () => {
  const app = await load();
  app.state.tasks.set('task-1', { agent: XSS, status: 'running' });
  app.renderTasks();

  const html = app.el('tasks').innerHTML;
  assert.ok(!html.includes('<img'), html);
  assert.ok(html.includes('&lt;img src=x onerror="alert(1)"&gt;'), html);
});

test('a task id containing markup is escaped too', async () => {
  const app = await load();
  app.state.tasks.set(XSS, { agent: 'plan', status: 'done' });
  app.renderTasks();
  assert.ok(!app.el('tasks').innerHTML.includes('<img'), app.el('tasks').innerHTML);
});

test('the task status becomes a class, so an odd status cannot inject one', async () => {
  const app = await load();
  app.state.tasks.set('t', { agent: 'plan', status: 'running" onmouseover="x' });
  app.renderTasks();
  const html = app.el('tasks').innerHTML;
  assert.ok(!html.includes('onmouseover="x"'), html);
  assert.ok(html.includes('&quot;'), html);
});

test('an empty task list says so', async () => {
  const app = await load();
  app.renderTasks();
  assert.match(app.el('tasks').innerHTML, /none/);
});

test('the status line names the agent and the model from /api/agents', async () => {
  const app = await load();
  app.renderStatusBar();
  const text = app.el('status-text').textContent;
  assert.match(text, /agent: general-purpose/);
  assert.match(text, /model: test-model-1/);
});

test('a usage event puts context percent and tok/s on the status line', async () => {
  const app = await load();
  app.applyEvent({ type: 'usage', data: { percent: 42.25, tps: 13.5, model: 'reported-model' } });
  const text = app.el('status-text').textContent;
  assert.match(text, /model: reported-model/); // what the model reported wins
  assert.match(text, /context: 42\.3%/);
  assert.match(text, /13\.5 tok\/s/);
});

test('context usage colours the status bar at 70% and 90%', async () => {
  const app = await load();
  const bar = app.el('prompt-status');

  app.applyEvent({ type: 'usage', data: { percent: 50 } });
  assert.equal(bar.classList.contains('ctx-warn'), false);
  assert.equal(bar.classList.contains('ctx-crit'), false);

  app.applyEvent({ type: 'usage', data: { percent: 75 } });
  assert.ok(bar.classList.contains('ctx-warn'));
  assert.equal(bar.classList.contains('ctx-crit'), false);

  app.applyEvent({ type: 'usage', data: { percent: 95 } });
  assert.ok(bar.classList.contains('ctx-crit'));
  assert.equal(bar.classList.contains('ctx-warn'), false);
});

// The bar beside the percentage, as the terminal draws one: the glance,
// with the number still the text. Scaled to the whole window and clamped,
// and named for a screen reader as a meter.
test('the context percentage has a bar beside it, filled to the percentage', async () => {
  const app = await load();
  const meter = () => app.el('status-text').children.find((c) => c.className === 'ctx-meter');
  app.renderStatusBar();
  assert.equal(meter(), undefined, 'a bar before any usage was reported');

  app.applyEvent({ type: 'usage', data: { percent: 42.25, tps: 13.5 } });
  const bar = meter().children.find((c) => c.className === 'ctx-bar');
  const fill = bar.children.find((c) => c.className === 'ctx-fill');
  assert.equal(meter().textContent, 'context: 42.3%');
  assert.equal(fill.style.width, '42.25%');
  assert.equal(bar.getAttribute('role'), 'meter');
  assert.equal(bar.getAttribute('aria-valuenow'), '42.3');
  assert.match(app.el('status-text').textContent, /context: 42\.3%  ·  13\.5 tok\/s/);

  app.applyEvent({ type: 'usage', data: { percent: 130 } });
  const over = meter().children.find((c) => c.className === 'ctx-bar').children[0];
  assert.equal(over.style.width, '100%');
  assert.equal(meter().textContent, 'context: 130.0%', 'the number is what was reported, unclamped');
});

test('a running tool and a queue are both reported while waiting', async () => {
  const app = await load();
  app.state.promptQueue = ['later'];
  app.state.runningTool = 'bash';
  app.state.waiting = true;
  app.renderStatusBar();
  // "esc to cancel" moved out of the text and became a button, which is
  // the half a host webview cannot swallow.
  assert.match(app.el('status-text').textContent, /bash… \(1 queued\)/);
  assert.equal(app.el('stop-btn').hidden, false);
});

test('the permission pill counts rules, and shouts when prompts are skipped', async () => {
  const app = await load();

  app.state.permissionRules = { bash: [{ match: 'npm *', decision: 'allow' }], read: [{ match: '*', decision: 'ask' }] };
  app.renderPermissionStatus();
  assert.equal(app.el('permission-status-btn').textContent, 'permissions: ask (2 rules)');

  // Per conversation as of v0.63.0: the pill reads the open session's
  // own answer, not the daemon default, or it would be describing
  // something other than what is in front of you.
  app.state.sessionPermissions = { skip_all: true };
  app.renderPermissionStatus();
  assert.equal(app.el('permission-status-btn').textContent, 'permissions: skip');
  assert.ok(app.el('permission-status-btn').classList.contains('skip'));

  // The middle state has its own words. "skip" would overstate it and
  // "ask" would understate it: tools do not ask, leaving the project does.
  app.state.sessionPermissions = { skip_all: false, skip_tools: true };
  app.renderPermissionStatus();
  assert.equal(app.el('permission-status-btn').textContent, 'permissions: tools skipped');
  assert.ok(!app.el('permission-status-btn').classList.contains('skip'));
});

test('a literal permission rule is marked exact in the rule list', async () => {
  const app = await load();
  app.state.permissionRules = {
    write_file: [{ match: '/proj/a*b', decision: 'allow', literal: true }, { match: '/proj/*.go', decision: 'allow' }],
  };
  app.internals.renderPermissionRulesList();
  const rows = Array.from(app.el('permission-rules-list').querySelectorAll('.rule-text'), (el) => el.textContent);
  assert.deepEqual(rows, ['write_file: "/proj/a*b" (exact) -> allow', 'write_file: "/proj/*.go" -> allow']);
});

test('auto-delegate on with no target agent says it is doing nothing', async () => {
  const app = await load();
  app.state.autoDelegate = true;
  app.state.autoDelegateAgent = '';
  app.renderAutoDelegate();
  assert.equal(app.el('auto-delegate-btn').textContent, 'auto-delegate: on (unconfigured)');

  app.state.autoDelegateAgent = 'plan';
  app.state.autoDelegateMatch = ['what is *'];
  app.renderAutoDelegate();
  assert.equal(app.el('auto-delegate-btn').textContent, 'auto-delegate: on');
  assert.match(app.el('auto-delegate-btn').title, /"plan" agent \(1 pattern\)/);
});

test('MCP server names and error details render as text', async () => {
  const app = await load();
  app.state.mcpServers = [
    { name: XSS, status: 'disconnected', detail: XSS },
    { name: 'filesystem', status: 'connected' },
  ];
  app.renderMCPServers();
  const html = app.el('mcp-servers').innerHTML;
  assert.ok(!html.includes('<img'), html);
  assert.ok(html.includes('filesystem'), html);
});

// The light is the whole point of the row: green when the server answered,
// blinking green while degraded, grey once it is down. A configured server
// that never came up has to appear too — omitting it made a broken server
// look like one nobody had set up.
test('each server gets a light matching its status', async () => {
  const app = await load();
  app.state.mcpServers = [
    { name: 'alive', status: 'connected' },
    { name: 'flaky', status: 'degraded', detail: 'call failed' },
    { name: 'dead', status: 'disconnected', detail: 'connection refused' },
  ];
  app.renderMCPServers();
  const html = app.el('mcp-servers').innerHTML;
  assert.match(html, /led led-connected/);
  assert.match(html, /led led-degraded/);
  assert.match(html, /led led-disconnected/);
  assert.ok(html.includes('dead'), html);
});

test('a status event replaces the whole list and re-renders', async () => {
  const app = await load();
  app.applyEvent({
    type: 'mcp.status',
    data: { servers: [{ name: 'filesystem', status: 'degraded', detail: 'timed out' }] },
  });
  const html = app.el('mcp-servers').innerHTML;
  assert.match(html, /led-degraded/);
  assert.ok(html.includes('filesystem'), html);
});

test('session titles and workspaces render as text', async () => {
  const app = await load();
  app.state.sessions = [{ id: 's1', title: XSS, workspace: XSS, created_at: '2026-01-02T03:04:05Z' }];
  app.renderSessionList();
  const html = app.el('session-list').innerHTML;
  assert.ok(!html.includes('<img'), html);
  assert.ok(html.includes('&lt;img'), html);
});

test('shortenPath keeps the tail and cuts at a separator', async () => {
  const app = await load();
  assert.equal(app.shortenPath('/short/path'), '/short/path');
  const long = '/Users/someone/very/deeply/nested/projects/localcode';
  const short = app.shortenPath(long);
  assert.ok(short.length <= 32, short);
  assert.ok(short.startsWith('…'), short);
  assert.ok(long.endsWith(short.slice(1)), short);
});

// Regression: switching agents mid-session left the previous agent's model
// on the status line. The usage event's model is preferred over the
// configured one — correct while one agent is answering, wrong the moment
// the agent changes, because no new usage arrives until the next turn ends.
test('switching agents updates the model even before the new one has answered', async () => {
  const app = await load();
  app.applyEvent({ type: 'usage', data: { percent: 10, model: 'test-model-1' } });
  app.applyEvent({ type: 'agent.switched', data: { agent: 'plan' } });
  const text = app.el('status-text').textContent;
  assert.match(text, /agent: plan/);
  assert.match(text, /model: test-model-2/, text);
});

// The context percentage is a reading of the history the daemon holds. An
// event that replaces that history takes the daemon's own count with it,
// and the status line has to let go of the reading too, or it shows the
// old fill over a conversation that is nearly empty until the next turn
// reports. The model and the rate stay: they are about the session.
for (const replaced of ['cleared', 'compacted', 'rewound', 'redone', 'debate.ended']) {
  test(`a ${replaced} event blanks the context percent but keeps the rate`, async () => {
    const app = await load();
    app.applyEvent({ type: 'usage', data: { percent: 85, tps: 13.5, model: 'reported-model' } });
    app.renderStatusBar();
    assert.match(app.el('status-text').textContent, /context: 85\.0%/);

    app.applyEvent({ type: replaced, data: { summary_length: 12, turn_text: 'x', collapsed: true } });
    app.renderStatusBar();
    const text = app.el('status-text').textContent;
    assert.doesNotMatch(text, /context:/, text);
    assert.match(text, /13\.5 tok\/s/, text);
  });
}

// A debate that ended with nothing to collapse left the history as it was,
// and the daemon's count with it. One from a daemon too old to say is let
// go of: a blank gauge refills on the next turn, a stale one misleads.
for (const [name, data, kept] of [
  ['nothing collapsed', { note: 'debate ended after 1 round.', collapsed: false }, true],
  ['an older daemon', { note: 'debate ended after 1 round.' }, false],
]) {
  test(`a debate.ended event from ${name} ${kept ? 'keeps' : 'blanks'} the context percent`, async () => {
    const app = await load();
    app.applyEvent({ type: 'usage', data: { percent: 85, tps: 13.5, model: 'reported-model' } });
    app.applyEvent({ type: 'debate.ended', data });
    app.renderStatusBar();
    const text = app.el('status-text').textContent;
    assert.equal(/context: 85\.0%/.test(text), kept, text);
  });
}

// A trim that dropped the oldest messages replaced the history, and the
// turn can still fail after it with no usage event to follow. Its notice
// says the history was replaced; any other recovered notice leaves the
// reading alone.
for (const [name, data, kept] of [
  ['a trim', { error: 'still too long', recovered: true, history_replaced: true }, false],
  ['another notice', { error: 'retrying', recovered: true }, true],
]) {
  test(`a recovered error from ${name} ${kept ? 'keeps' : 'blanks'} the context percent`, async () => {
    const app = await load();
    app.applyEvent({ type: 'usage', data: { percent: 85, tps: 13.5, model: 'reported-model' } });
    app.applyEvent({ type: 'error', data });
    app.renderStatusBar();
    const text = app.el('status-text').textContent;
    assert.equal(/context: 85\.0%/.test(text), kept, text);
  });
}
