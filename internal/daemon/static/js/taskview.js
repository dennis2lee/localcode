import {
  taskModal, taskModalTitle, taskModalBody, taskModalNote, taskCancelBtn, taskDeleteBtn, tasksDeleteAllBtn,
} from './dom.js';
import { createFollower } from './scroll.js';
import { session } from './state.js';
import * as apiClient from './api.js';
import { Modal } from './modal.js';
import { summarizeInput, appendError, prettyJSON } from './transcript.js';
import { renderMarkdown } from './markdown.js';
import { askConfirm } from './prompt.js';
import { renderTasks } from './render.js';
import { visibleText } from './format.js';

// A window on a background task.
//
// A task used to report three words about itself — its agent, its id, and
// one of "spawned"/"running"/"completed" — and nothing else, ever. What it
// was doing, how far it had got, whether it was stuck on something: none
// of that was anywhere, because a task's own conversation is a session
// nothing lists and nothing opens. "1 background task" that never
// finishes is not a progress report.
//
// A task *is* a session, so its log streams over exactly the same endpoint
// as a conversation's. This is that stream, rendered read-only: there is
// no prompt box, because talking to a task is not a thing — it was given
// its instructions when it was spawned.
export const taskView = new Modal(taskModal);

let stream = null;
let openTaskID = '';
// The status last shown for the open task, kept by showTaskButtons.
let openTaskStatus = '';

// A task's own transcript follows the newest output on the same terms as
// the main one: only while the reader is at the bottom of it. See
// scroll.js. There is no jump control in the modal — it is a small box
// with an obvious scrollbar, and the same window is reopened from the
// task list.
const follower = createFollower(taskModalBody);

// How much of a long task to load when opening it. Same reasoning as the
// transcript's own tail, and the same units — the daemon drops the
// fragments of finished replies, so this counts messages, not characters.
const TASK_TAIL = 200;

function line(cls, text) {
  const div = document.createElement('div');
  div.className = cls;
  div.textContent = text;
  follower.keeping(() => taskModalBody.appendChild(div));
  return div;
}

// The reply in progress, so streamed fragments extend one reply instead of
// producing one line per fragment, and the markdown it has so far, which
// is drawn again whole on every fragment as the transcript draws its own.
let currentEl = null;
let currentText = '';
// The newest reply in the window, and the one marked as the task's
// result (markResult). A background task's own log has no turn.done: it
// ends when the conversation that spawned it says so ("completed", or
// "done" for a scheduled run), so either says the work is over.
let lastReplyEl = null;
let resultEl = null;
let statusDone = false;
let turnDone = false;

// The task's replies are what a person opens this window for, and they
// were drawn as plain text in the same voice as everything around them:
// the instructions, every tool call with its whole input and result, and
// the status lines. They are rendered as markdown now, as in the
// transcript, and set apart (style.css, "The task window").
function reply(text) {
  const div = document.createElement('div');
  div.className = 'msg-model';
  div.innerHTML = renderMarkdown(text);
  follower.keeping(() => taskModalBody.appendChild(div));
  lastReplyEl = div;
  markResult();
  return div;
}

// instructions draws what the task was given, as markdown, as the
// replies are: a task's instructions are often a plan with headings,
// lists and code, and drawn as text they showed every # and * as typed.
// Long ones scroll inside a box of their own (style.css, "The task
// window"), whose scrollbar is always drawn: an overlay one, which shows
// only while scrolling, made a cut-off box look like the whole of it.
function instructions(text) {
  const div = document.createElement('div');
  div.className = 'msg-user task-input';
  div.innerHTML = renderMarkdown(text);
  follower.keeping(() => taskModalBody.appendChild(div));
  return div;
}

function drawReply(el, text) {
  follower.keeping(() => { el.innerHTML = renderMarkdown(text); });
}

// markResult marks the newest reply as the task's result once the work is
// over, so the answer reads at a glance among the workings above it. A
// reply that arrives after the status said so (the two come on different
// streams) takes the mark over.
function markResult() {
  if (!(statusDone || turnDone) || !lastReplyEl || lastReplyEl === resultEl) return;
  if (resultEl) resultEl.classList.remove('final');
  lastReplyEl.classList.add('final');
  resultEl = lastReplyEl;
}

function isDoneStatus(status) {
  return status === 'completed' || status === 'done';
}

// The tool calls still running, by tool_use_id, so the result can be put
// back on the row that asked for it.
//
// This window used to drop tool.end on the floor. A task showed "▸ bash
// go test ./..." and then, whatever happened next, nothing: no result, no
// success or failure, no sign the call had even ended. Watching a task
// meant watching the moment work started and never the moment it
// finished, which is the half you are usually waiting for.
const taskToolRows = new Map();

// waitingFor holds the ids of the permission requests this window drew as
// waiting, so a stale resolution is said only for one of them. The daemon
// sends one on every resume for every question before the resume point
// that nobody is waiting on, drawn or not.
const waitingFor = new Set();

// toolRow is the task window's version of the transcript's tool block:
// the same classes, so it is styled by the same rules, and the same
// shape, so a task's tools read like the main conversation's.
function toolRow(toolUseID, name, inputJSON) {
  const row = document.createElement('div');
  row.className = 'msg-toolcall running';

  const head = document.createElement('div');
  head.className = 'head';
  const marker = document.createElement('span');
  marker.className = 'marker';
  marker.textContent = '▸';
  const nameEl = document.createElement('span');
  nameEl.className = 'name';
  nameEl.textContent = name || 'tool';
  const argEl = document.createElement('span');
  argEl.className = 'arg';
  argEl.textContent = summarizeInput(inputJSON || '');
  const stateEl = document.createElement('span');
  stateEl.className = 'state';
  stateEl.textContent = 'running…';
  // appendChild one at a time, the way every other builder in the
  // shipped code does. The variadic append() is equivalent in a browser.
  head.appendChild(marker);
  head.appendChild(nameEl);
  head.appendChild(argEl);
  head.appendChild(stateEl);

  // Folded, as in the transcript: a call's whole input and result are
  // there for the asking, and were pushing the replies out of sight.
  const detail = document.createElement('pre');
  detail.className = 'detail';
  detail.hidden = true;
  detail.textContent = prettyJSON(inputJSON);
  head.title = 'Show or hide what this call was given and returned';
  head.addEventListener('click', () => { detail.hidden = !detail.hidden; });

  row.appendChild(head);
  row.appendChild(detail);
  follower.keeping(() => taskModalBody.appendChild(row));
  if (toolUseID) taskToolRows.set(toolUseID, { row, stateEl, marker, detail });
}

function finishToolRow(toolUseID, content, isError) {
  const entry = taskToolRows.get(toolUseID);
  if (!entry) return;
  taskToolRows.delete(toolUseID);
  const { row, stateEl, marker, detail } = entry;
  row.classList.remove('running');
  row.classList.toggle('failed', !!isError);
  marker.textContent = isError ? '✗' : '✓';
  const text = String(content ?? '');
  follower.keeping(() => {
    stateEl.textContent = isError ? 'failed' : `${text.split('\n').length} lines`;
    detail.textContent = `${detail.textContent}\n\n${text}`;
  });
}

function applyTaskEvent(ev) {
  const d = ev.data || {};
  switch (ev.type) {
    case 'message.user':
      currentEl = null;
      // New work: what came before it is not its answer.
      lastReplyEl = null;
      turnDone = false;
      if (typeof d.text === 'string') instructions(d.text);
      break;
    case 'message.part.delta':
      if (typeof d.text !== 'string') return;
      if (!currentEl) {
        currentText = '';
        currentEl = reply('');
      }
      currentText += d.text;
      drawReply(currentEl, currentText);
      break;
    case 'message.part.end':
      // The whole reply, written over what the fragments drew: a
      // reconnect can lose fragments. On replay the fragments of a
      // finished reply are not sent at all, and this draws it — see
      // collapseFinishedDeltas in the daemon.
      if (typeof d.text === 'string' && d.text) {
        if (currentEl) drawReply(currentEl, d.text);
        else reply(d.text);
      }
      currentEl = null;
      currentText = '';
      break;
    case 'tool.start':
      // The reply stays open: the daemon logs a message's tool.start
      // before its message.part.end, and the end belongs to the reply
      // above this row. Closing it here drew the reply a second time.
      toolRow(d.tool_use_id, d.name || '', d.input || '');
      break;
    case 'tool.end':
      currentEl = null;
      finishToolRow(d.tool_use_id, d.content, d.is_error);
      break;
    // A task waiting on a permission looked exactly like a task working,
    // which is the worst thing this window could get wrong: it is stuck,
    // it is stuck on something specific, and nothing said so. The answer
    // is given in the main window, where the prompt appears; this says
    // what it is waiting for and stops saying it when it is answered.
    //
    // A stale request is one the daemon is not waiting on and that
    // nothing in the log answers: the daemon that asked stopped first.
    // The task is not waiting for it, so the line does not say it is.
    case 'permission.request':
      currentEl = null;
      if (d.stale === true) {
        line('msg-tool', `⏹ permission left unanswered: [${visibleText(d.tool) || '?'}] ${visibleText(d.description) || ''}`);
      } else {
        line('msg-error', `⏸ waiting for permission: [${visibleText(d.tool) || '?'}] ${visibleText(d.description) || ''}`);
        if (d.id) waitingFor.add(d.id);
      }
      break;
    // A stale resolution is the daemon putting away a question this
    // window may still show as waiting: the daemon that asked stopped
    // while the window was open.
    case 'permission.resolved':
      if (d.stale === true) {
        if (waitingFor.delete(d.id)) {
          currentEl = null;
          line('msg-tool', '⏹ permission left unanswered');
        }
        break;
      }
      waitingFor.delete(d.id);
      currentEl = null;
      if (d.allow) line('msg-tool', '▶ permission granted');
      else if (d.unanswered || d.cancelled) line('msg-tool', '⏹ permission not answered');
      else line('msg-tool', '⛔ permission denied');
      break;
    // A task can delegate too, and a task waiting on its own children
    // with nothing on screen about them is the same gap one level down.
    case 'task.spawned':
      currentEl = null;
      line('msg-tool', `⇢ delegated to ${d.agent || '?'} (${d.task_id || ''})`);
      break;
    case 'task.status':
      currentEl = null;
      line('msg-tool', `⇠ ${d.task_id || 'task'}: ${d.status || ''}`);
      break;
    case 'delegated':
      currentEl = null;
      line('msg-tool', `⇢ handed to ${d.agent || '?'}`);
      break;
    case 'agent.switched':
      currentEl = null;
      line('msg-tool', `agent: ${d.agent || ''}`);
      break;
    case 'compacted':
      currentEl = null;
      line('msg-tool', `[the task's history was summarized to save context]`);
      break;
    case 'cleared':
      currentEl = null;
      line('msg-tool', '[cleared: the model starts fresh from here]');
      break;
    case 'rewound':
      currentEl = null;
      line('msg-tool', `[rewound one turn${d.turn_text ? ': ' + d.turn_text : ''}]`);
      break;
    // The end of the work, which had no marker at all: the last reply
    // simply stopped and you were left guessing whether more was coming.
    case 'turn.done':
      currentEl = null;
      abandonRunningToolRows();
      turnDone = true;
      markResult();
      line('msg-tool', '— finished —');
      break;
    case 'turn.cancelled':
      currentEl = null;
      abandonRunningToolRows();
      line('msg-tool', '— cancelled —');
      break;
    case 'error':
      currentEl = null;
      abandonRunningToolRows();
      line('msg-error', `Error: ${d.error || ''}`);
      break;
    default:
      break;
  }
}

// abandonRunningToolRows closes out any row still spinning when the work
// ends. A cancelled turn emits no tool.end for the call it stopped, so
// without this the row spins under the "cancelled" line forever.
function abandonRunningToolRows() {
  for (const [, entry] of taskToolRows) {
    entry.row.classList.remove('running');
    entry.marker.textContent = '–';
    entry.stateEl.textContent = 'did not finish';
  }
  taskToolRows.clear();
}

// about, when given, describes a session this panel has no row for: a
// scheduled task's run. Without it the window opens with the id as its
// title and no status, because session.tasks knows nothing about it.
export function openTaskView(taskID, about) {
  closeTaskStream();
  openTaskID = taskID;
  currentEl = null;
  currentText = '';
  lastReplyEl = null;
  resultEl = null;
  turnDone = false;

  const t = about || session.tasks.get(taskID);
  taskModalTitle.textContent = t && t.title ? t.title
    : (t && t.agent ? `${t.agent} — ${taskID}` : taskID);
  // The title is one line and clipped (style.css), so the whole of it is
  // on hover.
  taskModalTitle.title = taskModalTitle.textContent;
  taskModalBody.innerHTML = '';
  taskToolRows.clear();
  waitingFor.clear();
  // A newly opened task starts at its newest output, whatever the last
  // one this modal showed was left scrolled to.
  follower.force();
  taskModalNote.textContent = t ? `status: ${t.status}` : '';
  // A window opened on something this panel does not own gets no
  // buttons. Stop and Delete both act on the *task* — cancelTask by id,
  // deleteSession on the conversation — and neither is right for a
  // scheduled run: stopping it would reach a task manager that has never
  // heard of it, and deleting it would remove the transcript while
  // leaving the schedule's own row pointing at a session that is gone.
  // The row in the Scheduled tasks panel has its own delete, which
  // removes the booking and the run together.
  showTaskButtons(about ? '' : (t ? t.status : ''));
  // A scheduled run gets no buttons, and its status still says whether
  // its work is over.
  if (about) statusDone = isDoneStatus(about.status);

  stream = new EventSource(`/api/sessions/${taskID}/events?tail=${TASK_TAIL}`);
  stream.onmessage = (e) => {
    try { applyTaskEvent(JSON.parse(e.data)); } catch (err) { console.error('bad task event', err); }
  };
  taskView.open();
}

export function closeTaskView() {
  closeTaskStream();
  taskView.close();
}

function closeTaskStream() {
  if (stream) stream.close();
  stream = null;
  openTaskID = '';
}

// Says "cancelling" before the request rather than after it. The task can
// end while the request is in flight, and its status arrives through
// refreshTaskViewStatus; written after the reply, "cancelling" went back
// over a task that had already finished, beside the Delete button only a
// finished task gets. For the same reason a refusal is shown only while
// the task is still running: a stop refused because the work had already
// ended is not a failure to report.
export async function cancelOpenTask() {
  if (!openTaskID) return;
  const id = openTaskID;
  taskCancelBtn.disabled = true;
  taskModalNote.textContent = 'status: cancelling…';
  try {
    await apiClient.cancelTask(id);
  } catch (err) {
    if (openTaskID !== id || !isRunningStatus(openTaskStatus)) return;
    taskModalNote.textContent = `could not stop this task: ${err}`;
    taskCancelBtn.disabled = false;
  }
}

// "detached" is a synchronous sub-agent its turn let go of: it carries on
// in the background until it reports how it ended, and it can be stopped
// like any other running task.
export function isRunningStatus(status) {
  return status === 'running' || status === 'spawned' || status === 'detached';
}

// showTaskButtons offers exactly one of the two, because they are the
// same question at two different moments: a task that is running can be
// stopped, and a task that has finished can be thrown away. Neither is
// useful at the other's moment, and both at once would put a Delete
// beside a Stop for work still going on.
function showTaskButtons(status) {
  openTaskStatus = status;
  statusDone = isDoneStatus(status);
  markResult();
  const running = isRunningStatus(status);
  taskCancelBtn.style.display = running ? '' : 'none';
  taskCancelBtn.disabled = false;
  // Not for a task with no status at all: that is a window opened on
  // something the panel has no record of, and offering to delete it
  // would be offering to delete what might still be working.
  taskDeleteBtn.style.display = (!running && status) ? '' : 'none';
  taskDeleteBtn.disabled = false;
}

// refreshTaskViewStatus keeps the open window's status line and its
// buttons honest when a task.status event lands for the task being
// watched: a task that finishes while you are reading it stops offering
// to be stopped and starts offering to be removed.
export function refreshTaskViewStatus(taskID, status) {
  if (!taskView.isOpen || taskID !== openTaskID) return;
  taskModalNote.textContent = `status: ${status}`;
  showTaskButtons(status);
}

// deleteOpenTask removes a finished task's conversation for good.
//
// The work is over and its transcript is the only thing left, so this is
// one way to be rid of a row that has served its purpose; the row's own
// delete button is the other. Both go through the conversation's task
// route, which deletes the task's session and records the removal on the
// parent's log, where the row in the panel comes from, so it does not
// come back on the next reload.
export async function deleteOpenTask() {
  if (!openTaskID) return;
  const id = openTaskID;
  const sessionID = session.sessionID;
  taskDeleteBtn.disabled = true;
  try {
    await apiClient.deleteTask(sessionID, id);
  } catch (err) {
    if (!isGone(err)) {
      taskModalNote.textContent = `could not delete this task: ${err}`;
      taskDeleteBtn.disabled = false;
      return;
    }
    dropTaskRow(sessionID, id);
  }
  // This window has nothing left to show. The row goes on the
  // task.status "deleted" the daemon has just recorded.
  closeTaskView();
}

// isGone is the daemon saying there is no such task in this conversation:
// another window or client deleted it first. The row is out of date, not
// the delete wrong, so it goes.
function isGone(err) {
  return err instanceof apiClient.ApiError && err.status === 404;
}

// dropTaskRow takes a row the daemon no longer has off the panel, if the
// panel is still showing the conversation it belonged to. Only for that:
// a row that was deleted goes on the daemon's task.status "deleted", which
// arrives after anything else the task had to say. Taken off here instead,
// on the reply, a status still on its way (the "cancelled" of a task the
// delete stopped) drew the row again until the "deleted" behind it came.
function dropTaskRow(sessionID, taskID) {
  if (session.sessionID !== sessionID) return;
  if (session.tasks.delete(taskID)) renderTasks();
}

// taskDeleted closes the task window if it is showing a task that has
// just been deleted, from this window's own buttons or anywhere else.
export function taskDeleted(taskID) {
  if (taskView.isOpen && taskID === openTaskID) closeTaskView();
}

// deleteTask removes one row from the panel: the task's conversation,
// everything it delegated in turn, and the row itself. A finished task
// goes on the click, the way a scheduled task's row does. A running one
// is stopped first and loses whatever it had not finished, so that one
// asks.
export async function deleteTask(taskID) {
  const sessionID = session.sessionID;
  const t = session.tasks.get(taskID);
  if (!t || t.deleting) return;
  if (isRunningStatus(t.status)) {
    const name = t.agent ? `The ${t.agent} task` : 'This task';
    const ok = await askConfirm('Delete running task',
      `${name} (${taskID}) is still running. Stop it and delete it? Its transcript is deleted too. This cannot be undone.`,
      { okLabel: 'Stop and delete', danger: true });
    if (!ok) return;
  }
  // Read again after the question: the row can have gone, or the panel
  // moved to another conversation, while it was on screen.
  const row = session.sessionID === sessionID ? session.tasks.get(taskID) : null;
  if (!row || row.deleting) return;
  // Disabled until the row goes, which is when the daemon's record of the
  // removal arrives, so a second click cannot send a second delete.
  row.deleting = true;
  row.deleteError = '';
  renderTasks();
  try {
    await apiClient.deleteTask(sessionID, taskID);
  } catch (err) {
    if (isGone(err)) {
      taskDeleted(taskID);
      dropTaskRow(sessionID, taskID);
      return;
    }
    row.deleting = false;
    row.deleteError = `could not delete: ${err.message || err}`;
    if (session.sessionID === sessionID && session.tasks.get(taskID) === row) renderTasks();
  }
}

// deleteAllTasks empties the panel. Always asked, because it is every row
// at once, and the question says how many are still working.
export async function deleteAllTasks() {
  const sessionID = session.sessionID;
  // Not the rows already on their way out: a delete of each is in flight.
  const rows = [...session.tasks.values()].filter((t) => !t.deleting);
  const count = rows.length;
  if (count === 0) return;
  const running = rows.filter((t) => isRunningStatus(t.status)).length;
  const what = count === 1 ? 'the 1 background task' : `all ${count} background tasks`;
  const stopping = running === 0 ? ''
    : (running === 1 ? ' 1 is still running and will be stopped.' : ` ${running} are still running and will be stopped.`);
  const ok = await askConfirm('Delete all background tasks',
    `Delete ${what} of this conversation?${stopping} Their transcripts are deleted too. This cannot be undone.`,
    { okLabel: 'Delete all', danger: true });
  if (!ok || session.sessionID !== sessionID) return;
  // The rows go one by one as the daemon records each removal. Until then
  // their own buttons are off, as a single delete's is.
  for (const t of rows) t.deleting = true;
  tasksDeleteAllBtn.disabled = true;
  renderTasks();
  try {
    await apiClient.deleteAllTasks(sessionID);
  } catch (err) {
    for (const t of rows) t.deleting = false;
    if (session.sessionID === sessionID) renderTasks();
    appendError(`could not delete the background tasks: ${err.message || err}`);
  } finally {
    tasksDeleteAllBtn.disabled = false;
  }
}
