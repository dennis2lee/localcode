'use strict';

// A background task reported three words about itself — its agent, its id,
// and one of "spawned"/"running"/"completed" — and nothing else, ever.
// What it was doing, how far it had got, whether it was stuck: none of
// that was anywhere, because a task's own conversation is a session
// nothing listed and nothing opened. "1 background task" that never
// finishes is not a progress report.

const test = require('node:test');
const assert = require('node:assert/strict');

const { load } = require('./harness');

function spawnTask(app, taskID = 'task-1') {
  app.sse.emit({ seq: 1, type: 'task.spawned', data: { task_id: taskID, agent: 'explore' } });
  app.sse.emit({ seq: 2, type: 'task.status', data: { task_id: taskID, status: 'running' } });
}

test('the panel says what a running task is doing, not just that it is running', async () => {
  const app = await load();
  spawnTask(app);
  assert.match(app.el('tasks').innerHTML, /running/);

  app.sse.emit({ type: 'task.progress', data: { task_id: 'task-1', doing: 'bash' } });
  assert.match(app.el('tasks').innerHTML, /bash/, app.el('tasks').innerHTML);
});

test('a finished task stops saying what it was doing', async () => {
  const app = await load();
  spawnTask(app);
  app.sse.emit({ type: 'task.progress', data: { task_id: 'task-1', doing: 'look: 2 of 4 finished' } });
  assert.match(app.el('tasks').innerHTML, /2 of 4 finished/);

  app.sse.emit({ seq: 3, type: 'task.status', data: { task_id: 'task-1', status: 'completed' } });
  assert.doesNotMatch(app.el('tasks').innerHTML, /2 of 4 finished/, app.el('tasks').innerHTML);
});

test('clicking a task opens its own conversation', async () => {
  const app = await load();
  spawnTask(app);

  app.el('tasks').children[0].click();
  await app.settle();

  assert.equal(app.taskView.isOpen, true, 'the task window did not open');
  assert.match(app.el('task-modal-title').textContent, /explore/);
  assert.match(app.el('task-modal-title').textContent, /task-1/);
  // A task still running is one you can stop.
  assert.equal(app.el('task-cancel').style.display, '');
});

test('a finished task can be read but not stopped', async () => {
  const app = await load();
  spawnTask(app);
  app.sse.emit({ seq: 3, type: 'task.status', data: { task_id: 'task-1', status: 'completed' } });

  app.el('tasks').children[0].click();
  await app.settle();

  assert.equal(app.taskView.isOpen, true);
  assert.equal(app.el('task-cancel').style.display, 'none');
});

test('stopping an open task asks the daemon to cancel it', async () => {
  const app = await load({ routes: { 'POST /api/tasks/task-1/cancel': { cancelled: true } } });
  spawnTask(app);
  app.el('tasks').children[0].click();
  await app.settle();

  app.el('task-cancel').click();
  await app.settle();

  assert.equal(app.callsTo('POST', '/api/tasks/task-1/cancel').length, 1);
});

// The window watching a task has to notice when the task ends, or it goes
// on offering a stop button for something that already finished.
test('a task that finishes while being watched updates its own window', async () => {
  const app = await load();
  spawnTask(app);
  app.el('tasks').children[0].click();
  await app.settle();
  assert.equal(app.el('task-cancel').style.display, '');

  app.sse.emit({ seq: 3, type: 'task.status', data: { task_id: 'task-1', status: 'completed' } });

  assert.match(app.el('task-modal-note').textContent, /completed/);
  assert.equal(app.el('task-cancel').style.display, 'none');
});

// openWatching opens the task window and returns the stream feeding it,
// which is the task's own session stream rather than the conversation's.
async function openWatching(app, taskID = 'task-1') {
  app.el('tasks').children[0].click();
  await app.settle();
  const s = app.streamFor(`/api/sessions/${taskID}/events`);
  assert.ok(s, 'the task window opened no stream on the task session');
  return s;
}

// A tool call that starts and never visibly ends is the half you are
// usually waiting for. tool.end was dropped on the floor here: the window
// showed work beginning and nothing at all about how it went.
test('a task shows what its tools returned, not just that they started', async () => {
  const app = await load();
  spawnTask(app);
  const s = await openWatching(app);

  s.emit({ type: 'tool.start', data: { tool_use_id: 't1', name: 'bash', input: '{"command":"go test ./..."}' } });
  const body = app.el('task-modal-body');
  assert.match(body.innerHTML, /bash/, 'the call is not shown');
  assert.match(body.innerHTML, /running/, 'a started call should say it is running');

  s.emit({ type: 'tool.end', data: { tool_use_id: 't1', content: 'ok\nall tests pass', is_error: false } });
  assert.match(body.textContent, /all tests pass/, 'the result never reached the window');
  assert.doesNotMatch(body.innerHTML, /running…/, 'the call still says it is running after it ended');
});

test('a failed tool call is marked as failed', async () => {
  const app = await load();
  spawnTask(app);
  const s = await openWatching(app);

  s.emit({ type: 'tool.start', data: { tool_use_id: 't1', name: 'bash', input: '{}' } });
  s.emit({ type: 'tool.end', data: { tool_use_id: 't1', content: 'exit status 1', is_error: true } });

  assert.match(app.el('task-modal-body').innerHTML, /failed/);
});

// A task blocked on a permission looked exactly like a task working,
// which is the worst thing this window could get wrong.
test('a task waiting on a permission says so', async () => {
  const app = await load();
  spawnTask(app);
  const s = await openWatching(app);

  s.emit({ type: 'permission.request', data: { id: 'p1', tool: 'bash', description: 'rm -rf build' } });
  const body = app.el('task-modal-body');
  assert.match(body.textContent, /waiting for permission/);
  assert.match(body.textContent, /rm -rf build/, 'it should say what it is waiting on');

  // The event's own shape: the field is "allow". The window read
  // "allowed", so every answer, yes included, said denied.
  s.emit({ type: 'permission.resolved', data: { id: 'p1', allow: true, scope: 'once' } });
  assert.match(body.textContent, /permission granted/);
  s.emit({ type: 'permission.resolved', data: { id: 'p2', allow: false, scope: 'once' } });
  assert.match(body.textContent, /permission denied/);
  s.emit({ type: 'permission.resolved', data: { id: 'p3', allow: false, scope: 'once', unanswered: true } });
  assert.match(body.textContent, /permission not answered/);
});

// A task can delegate, and a task waiting on its own children with
// nothing on screen about them is the same gap one level down.
test('a task shows the work it delegates', async () => {
  const app = await load();
  spawnTask(app);
  const s = await openWatching(app);

  s.emit({ type: 'task.spawned', data: { task_id: 'task-2', agent: 'librarian' } });
  assert.match(app.el('task-modal-body').textContent, /librarian/);
});

// The end of the work had no marker at all: the last reply stopped and
// you were left guessing whether more was coming.
test('a task says when it has finished', async () => {
  const app = await load();
  spawnTask(app);
  const s = await openWatching(app);

  s.emit({ type: 'tool.start', data: { tool_use_id: 't1', name: 'bash', input: '{}' } });
  s.emit({ type: 'turn.done', data: {} });

  const body = app.el('task-modal-body');
  assert.match(body.textContent, /finished/);
  // And a call the turn ended without finishing stops spinning, rather
  // than sitting under the "finished" line forever.
  assert.doesNotMatch(body.innerHTML, /running…/);
});

// A finished task's transcript is the only thing left of it, so being
// able to throw it away is the other half of being able to read it.
test('a finished task offers a delete button, and a running one does not', async () => {
  const app = await load();
  spawnTask(app);
  await openWatching(app);
  assert.equal(app.el('task-delete').style.display, 'none', 'work still running is not for deleting');

  app.sse.emit({ seq: 3, type: 'task.status', data: { task_id: 'task-1', status: 'completed' } });
  await app.settle();
  assert.equal(app.el('task-delete').style.display, '', 'a finished task has nothing left but its record');
  assert.equal(app.el('task-cancel').style.display, 'none', 'there is nothing left to stop');
});

test('deleting a finished task removes its conversation and its row', async () => {
  const app = await load({ routes: { 'DELETE /api/sessions/sess-1/tasks/task-1': { status: 204 } } });
  spawnTask(app);
  app.sse.emit({ seq: 3, type: 'task.status', data: { task_id: 'task-1', status: 'completed' } });
  app.el('tasks').children[0].click();
  await app.settle();

  app.el('task-delete').click();
  await app.settle();

  // Through the conversation's task route, which also removes a row
  // whose session is already gone.
  assert.equal(app.callsTo('DELETE', '/api/sessions/sess-1/tasks/task-1').length, 1);
  assert.equal(app.taskView.isOpen, false, 'the window has nothing left to show');

  // The row is built from this session's own task.spawned, so it comes
  // back on the next reload unless the removal is recorded there too.
  // The daemon records it as a status; this is the client acting on it.
  app.sse.emit({ seq: 4, type: 'task.status', data: { task_id: 'task-1', status: 'deleted' } });
  assert.match(app.el('tasks').innerHTML, /none/, 'the row outlived the conversation');
});

// The task can end while the stop request is in flight. Its status lands
// first and the reply after it, and the reply used to write "cancelling"
// over the status that had already arrived, beside a Delete button that
// only a finished task gets. A task that showed "status: cancelling…"
// forever had in fact stopped.
test('a task that ends while the stop request is in flight shows how it ended', async () => {
  let answer;
  const app = await load({ routes: {
    'POST /api/tasks/task-1/cancel': () => new Promise((resolve) => { answer = resolve; }),
  } });
  spawnTask(app);
  app.el('tasks').children[0].click();
  await app.settle();

  app.el('task-cancel').click();
  await app.settle();
  assert.match(app.el('task-modal-note').textContent, /cancelling/);

  app.sse.emit({ seq: 3, type: 'task.status', data: { task_id: 'task-1', status: 'cancelled' } });
  await app.settle();
  answer({ status: 202 });
  await app.settle();

  assert.match(app.el('task-modal-note').textContent, /status: cancelled/);
  assert.equal(app.el('task-delete').style.display, '');
});

// And a stop the daemon refuses because the work already ended is not a
// failure to report over the status that says it ended.
test('a stop refused because the task already ended leaves its status', async () => {
  let answer;
  const app = await load({ routes: {
    'POST /api/tasks/task-1/cancel': () => new Promise((resolve) => { answer = resolve; }),
  } });
  spawnTask(app);
  app.el('tasks').children[0].click();
  await app.settle();

  app.el('task-cancel').click();
  await app.settle();
  app.sse.emit({ seq: 3, type: 'task.status', data: { task_id: 'task-1', status: 'completed' } });
  await app.settle();
  answer({ status: 404, body: { error: 'no such task' } });
  await app.settle();

  assert.match(app.el('task-modal-note').textContent, /status: completed/);
});

// While it is still running, a refusal is said, and the button comes back.
test('a stop refused while the task runs says so', async () => {
  const app = await load({ routes: {
    'POST /api/tasks/task-1/cancel': { status: 500, body: { error: 'boom' } },
  } });
  spawnTask(app);
  app.el('tasks').children[0].click();
  await app.settle();

  app.el('task-cancel').click();
  await app.settle();
  assert.match(app.el('task-modal-note').textContent, /could not stop this task/);
  assert.equal(app.el('task-cancel').disabled, false);
});

// A task's reply that asked for a tool was drawn twice, as the TUI drew
// it: tool.start closed the reply, and the message.part.end that the
// daemon logs after every tool.start of the message found nothing open
// and drew the whole reply again below the call. The end now writes the
// reply where it is, and a re-open, which replays such a reply as one
// fragment in its place, draws it once too.
test('a task reply that asked for a tool is drawn once, above the call', async () => {
  const app = await load();
  spawnTask(app);
  const s = await openWatching(app);

  s.emit({ type: 'message.part.delta', data: { text: 'Let me ' } });
  s.emit({ type: 'message.part.delta', data: { text: 'run' } });
  s.emit({ type: 'tool.start', data: { tool_use_id: 't1', name: 'bash', input: '{"command":"go test ./..."}' } });
  s.emit({ type: 'message.part.end', data: { text: 'Let me run the tests.' } });
  s.emit({ type: 'tool.end', data: { tool_use_id: 't1', content: 'ok', is_error: false } });
  s.emit({ type: 'message.part.delta', data: { text: 'All pass.' } });
  s.emit({ type: 'message.part.end', data: { text: 'All pass.' } });

  const text = app.el('task-modal-body').textContent;
  assert.equal(text.split('Let me run the tests.').length - 1, 1, text);
  assert.equal(text.split('All pass.').length - 1, 1, text);
  assert.ok(text.indexOf('Let me run the tests.') < text.indexOf('bash'), text);
  assert.ok(text.indexOf('bash') < text.indexOf('All pass.'), text);
});

// A task's replies are what the window is opened for, and they were plain
// text in the same voice as the instructions, every tool call with its
// whole input and result, and the status lines around them. They are
// rendered as markdown now, as in the transcript, while they stream and
// when they end.
test('a task\'s replies are rendered as markdown', async () => {
  const app = await load();
  spawnTask(app);
  const s = await openWatching(app);
  const body = app.el('task-modal-body');

  s.emit({ type: 'message.part.delta', data: { text: '## Found\n\nThe **cause** is in ' } });
  s.emit({ type: 'message.part.delta', data: { text: '`handoff.go`:\n\n- one\n- two\n' } });
  // The test DOM keeps innerHTML as written, so the markup is read there.
  let reply = body.querySelector('.msg-model');
  assert.ok(reply, 'no reply block');
  assert.match(reply.innerHTML, /<h2>Found<\/h2>/);
  assert.match(reply.innerHTML, /<strong>cause<\/strong>/);
  assert.match(reply.innerHTML, /<code>handoff\.go<\/code>/);
  assert.equal(reply.innerHTML.split('<li>').length - 1, 2, reply.innerHTML);

  s.emit({ type: 'message.part.end', data: { text: 'Done:\n\n```go\nfunc main() {}\n```\n' } });
  reply = body.querySelector('.msg-model');
  assert.match(reply.innerHTML, /<pre><code class="language-go">/, reply.innerHTML);
  assert.equal(body.querySelectorAll('.msg-model').length, 1, 'the end drew a second reply');
});

test('a task\'s reply cannot put markup of its own in the window', async () => {
  const app = await load();
  spawnTask(app);
  const s = await openWatching(app);
  s.emit({ type: 'message.part.end', data: { text: 'see <img src=x onerror="alert(1)"> and <b>this</b>' } });
  const reply = app.el('task-modal-body').querySelector('.msg-model');
  assert.doesNotMatch(reply.innerHTML, /<img|<b>/, reply.innerHTML);
  assert.match(reply.innerHTML, /&lt;img src=x/);
});

// A call's input and result are there for the asking, folded as in the
// transcript: shown whole, they pushed the replies out of sight.
test('a task\'s tool calls are folded until clicked', async () => {
  const app = await load();
  spawnTask(app);
  const s = await openWatching(app);
  s.emit({ type: 'tool.start', data: { tool_use_id: 't1', name: 'bash', input: '{"command":"go test ./..."}' } });
  s.emit({ type: 'tool.end', data: { tool_use_id: 't1', content: 'ok\nall tests pass', is_error: false } });
  const row = app.el('task-modal-body').querySelector('.msg-toolcall');
  const detail = row.querySelector('.detail');
  assert.equal(detail.hidden, true, 'the call is not folded');
  assert.match(detail.textContent, /"command": "go test/, 'the input is not laid out');
  row.querySelector('.head').click();
  assert.equal(detail.hidden, false, 'a click did not open it');
  row.querySelector('.head').click();
  assert.equal(detail.hidden, true, 'a second click did not fold it');
});

// The reply that ends a turn is the task's result, and says so.
test('the last reply of a finished turn is marked as the result', async () => {
  const app = await load();
  spawnTask(app);
  const s = await openWatching(app);
  s.emit({ type: 'message.user', data: { text: 'find the bug' } });
  s.emit({ type: 'message.part.end', data: { text: 'Let me look.' } });
  s.emit({ type: 'tool.start', data: { tool_use_id: 't1', name: 'grep', input: '{}' } });
  s.emit({ type: 'tool.end', data: { tool_use_id: 't1', content: 'x.go:3', is_error: false } });
  s.emit({ type: 'message.part.end', data: { text: 'The bug is on line 3.' } });
  const replies = () => [...app.el('task-modal-body').querySelectorAll('.msg-model')];
  assert.equal(replies().filter((r) => r.classList.contains('final')).length, 0, 'marked before the turn ended');
  s.emit({ type: 'turn.done', data: {} });
  const marked = replies().filter((r) => r.classList.contains('final'));
  assert.equal(marked.length, 1);
  assert.match(marked[0].innerHTML, /The bug is on line 3\./);
  // A turn cancelled has no result.
  s.emit({ type: 'message.user', data: { text: 'again' } });
  s.emit({ type: 'message.part.end', data: { text: 'Starting.' } });
  s.emit({ type: 'turn.cancelled', data: {} });
  assert.equal(replies().filter((r) => r.classList.contains('final')).length, 1);
});

// A background task's own log has no turn.done: it ends when the
// conversation that spawned it says "completed". That marks the result,
// whether it comes while the window is open or before it was opened, and
// whichever of the two streams arrives first.
test('a task that completes has its last reply marked as the result', async () => {
  const app = await load();
  spawnTask(app);
  const s = await openWatching(app);
  const finals = () => [...app.el('task-modal-body').querySelectorAll('.msg-model')].filter((r) => r.classList.contains('final'));
  s.emit({ type: 'message.part.end', data: { text: 'Looking.' } });
  assert.equal(finals().length, 0, 'marked while the task still runs');

  app.sse.emit({ seq: 3, type: 'task.status', data: { task_id: 'task-1', status: 'completed' } });
  await app.settle();
  assert.equal(finals().length, 1);
  // The answer arrives on the task's stream after the status did.
  s.emit({ type: 'message.part.end', data: { text: 'The answer.' } });
  assert.equal(finals().length, 1, 'the mark did not move, or was doubled');
  assert.match(finals()[0].innerHTML, /The answer\./);
});

test('a task opened after it completed shows its last reply as the result', async () => {
  const app = await load();
  spawnTask(app);
  app.sse.emit({ seq: 3, type: 'task.status', data: { task_id: 'task-1', status: 'completed' } });
  await app.settle();
  const s = await openWatching(app);
  s.emit({ type: 'message.user', data: { text: 'look it up' } });
  s.emit({ type: 'message.part.end', data: { text: 'Looking.' } });
  s.emit({ type: 'message.part.end', data: { text: 'Found it.' } });
  const finals = [...app.el('task-modal-body').querySelectorAll('.msg-model')].filter((r) => r.classList.contains('final'));
  assert.equal(finals.length, 1);
  assert.match(finals[0].innerHTML, /Found it\./);
});

// The instructions a task was given are often a plan with headings, lists
// and code. They are rendered as markdown too, and long ones scroll in a
// box of their own with a scrollbar that is always drawn, so they never
// fill the window.
test('a task\'s instructions are rendered as markdown, in a box that scrolls', async () => {
  const app = await load();
  spawnTask(app);
  const s = await openWatching(app);
  const body = app.el('task-modal-body');
  s.emit({ type: 'message.user', data: { text: '# Plan\n\nRead `restore.go` and **check**:\n\n1. one\n2. two\n\n<img src=x onerror="alert(1)">' } });
  const input = body.querySelector('.task-input');
  assert.ok(input, 'no instructions block');
  assert.ok(input.classList.contains('msg-user'));
  assert.match(input.innerHTML, /<h1>Plan<\/h1>/);
  assert.match(input.innerHTML, /<code>restore\.go<\/code>/);
  assert.match(input.innerHTML, /<strong>check<\/strong>/);
  assert.equal(input.innerHTML.split('<li>').length - 1, 2, input.innerHTML);
  assert.doesNotMatch(input.innerHTML, /<img/, 'the instructions put markup of their own in the window');
});

// The instructions were set at the fine size, too small to read beside
// the replies. They are set in the replies' face, size and line height,
// and so is a scheduled task's prompt in its own window.
test('the instructions box is bounded, its scrollbar is always drawn, and it is set as the replies are', () => {
  // CRLF to LF: a Windows checkout has CRLF line ends, and the shared
  // rule's selector list is looked up across a line end.
  const css = require('node:fs').readFileSync(require('node:path').join(__dirname, '../../internal/daemon/static/style.css'), 'utf8').replace(/\r\n/g, '\n');
  const rule = (sel) => {
    const i = css.indexOf(`${sel} {`);
    assert.ok(i >= 0, `no rule for ${sel}`);
    return css.slice(i, css.indexOf('}', i));
  };
  // Every rule for one selector, since the replies' has more than one.
  const rules = (sel) => {
    let out = '';
    for (let i = css.indexOf(`${sel} {`); i >= 0; i = css.indexOf(`${sel} {`, i + 1)) {
      out += css.slice(i, css.indexOf('}', i));
    }
    return out;
  };
  const both = (sel) => `#task-modal-body .msg-user${sel},\n#schedule-details-prompt${sel}`;
  const box = rule(both(''));
  assert.match(box, /overflow-y:\s*auto/);
  assert.match(box, /overflow-wrap:\s*anywhere/);
  assert.match(box, /white-space:\s*normal/, 'pre-wrap draws the newlines between rendered blocks as blank lines');
  const reply = rules('#task-modal-body .msg-model');
  for (const prop of ['font-family', 'font-size', 'line-height']) {
    const want = reply.match(new RegExp(`${prop}:\\s*([^;]+);`));
    assert.ok(want, `the replies set no ${prop}`);
    assert.ok(box.includes(`${prop}: ${want[1]};`), `the instructions' ${prop} is not the replies' ${want[1]}`);
  }
  assert.match(rule('#task-modal-body .msg-user'), /max-height:\s*min\(33%,/);
  assert.match(rule(both('::-webkit-scrollbar')), /width:\s*8px/);
  assert.match(rule(both('::-webkit-scrollbar-thumb')), /background:\s*var\(--border\)/);
});
