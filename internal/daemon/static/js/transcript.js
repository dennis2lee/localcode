import { transcriptEl, jumpBottomBtn } from './dom.js';
import { renderMarkdown } from './markdown.js';
import { createFollower } from './scroll.js';
import { app, session } from './state.js';
import { editDiffForTool, diffMaxRenderLines } from './diff.js';
import { closeFind, findRefresh } from './find.js';

// The transcript follows the newest output only while the reader is at
// the bottom of it. See scroll.js: this is the module that owns
// transcriptEl, so it owns the following too, and every change to the
// content below goes through change() rather than writing
// scrollTop itself.
const follower = createFollower(transcriptEl, (following) => {
  jumpBottomBtn.hidden = following;
});
// lastLanding is where the last jump put the view: the prompt it landed on
// and the scrollTop it left, which is less than the prompt's position when
// the browser stopped at the end of the content. See jumpToTurn.
let lastLanding = null;

jumpBottomBtn.addEventListener('click', () => scrollToBottom());

// scrollToBottom is the deliberate one: the reader asked to be at the
// bottom (sent a prompt, opened a session), so following resumes whether
// or not they had scrolled away. A walk through the turns starts over
// from there too: in a transcript too short to scroll, the view does not
// move when a prompt is sent, and the walk would otherwise carry on from
// the turn it last landed on instead of starting at the newest.
export function scrollToBottom() {
  lastLanding = null;
  follower.force();
}

// Every change to the transcript goes through one of these two, and the
// difference between them is whether an open find bar is told about it.
//
// change tells it. changeQuietly does not, and there are exactly two
// callers: the model's reply and its thinking, both of which rewrite
// their element once per fragment. Searching the whole conversation per
// token is the one cost worth avoiding, and turn.done tells the bar when
// those two have stopped.
//
// The default is to tell. It was the other way round first — one caller
// announced, the rest silent — and what that produced was three handlers
// naming the refresh by hand with one of them in the wrong place, and
// every writer that was not thought of drawing text nobody could find.
// A kind of message added later is searchable by being written the
// ordinary way.
function change(mutate) {
  const out = follower.keeping(mutate);
  findRefresh();
  return out;
}

function changeQuietly(mutate) {
  return follower.keeping(mutate);
}

// The only module allowed to touch transcriptEl. Everything goes through
// createElement/textContent — no call site anywhere else builds an HTML
// string for the transcript, which is what closes the escape-a-string class
// of bug (B5) for good: there is nowhere left to forget it.
function appendDiv(cls, text) {
  const div = document.createElement('div');
  div.className = cls;
  div.textContent = text;
  change(() => transcriptEl.appendChild(div));
  return div;
}

// A user turn is two elements: the separator that says a turn starts
// here and names who is speaking, and the prompt itself.
//
// Two rather than one because they are marking different things — the
// separator spans the column and belongs to the boundary, the prompt
// carries the rule down its own left edge and belongs to the message —
// and CSS cannot draw the first from inside the second's border box.
// They are created and removed together; see resolvePendingUser, which
// has to take the pair back out when the real message lands.
function appendUserBlock(text, pending, images = []) {
  const sep = document.createElement('div');
  sep.className = pending ? 'turn-sep pending' : 'turn-sep';
  // A text node, not a ::before content string: this is the only thing
  // left saying "you" once the inline prefix is gone, so it has to be
  // readable by a screen reader and findable by the browser's own find.
  sep.appendChild(document.createTextNode('You'));
  // The time goes on the boundary rather than on every line: a
  // transcript is read as a conversation, and a column of times down the
  // side of one is noise. What somebody asking "when did this happen"
  // wants is when the turn started.
  if (app.showTimestamps) {
    const at = document.createElement('span');
    at.className = 'turn-time';
    at.textContent = new Date().toLocaleTimeString();
    sep.appendChild(at);
  }

  const div = document.createElement('div');
  div.className = pending ? 'msg-user pending' : 'msg-user';
  if (text) {
    div.textContent = text;
  }
  if (images && images.length > 0) {
    const imgContainer = document.createElement('div');
    imgContainer.className = 'msg-images';
    for (const img of images) {
      const el = document.createElement('img');
      el.className = 'msg-image';
      el.src = `data:${img.media_type};base64,${img.data}`;
      el.alt = 'attached image';
      imgContainer.appendChild(el);
    }
    div.appendChild(imgContainer);
  }

  change(() => {
    transcriptEl.appendChild(sep);
    transcriptEl.appendChild(div);
  });
  return { sep, div };
}

export function appendUser(text, images) {
  const { div } = appendUserBlock(text, false, images);
  scrollToBottom();
  return div;
}

// A prompt shows a placeholder straight away — the wait until the model is
// handed it can be seconds (a turn starting) or minutes (a turn already
// running), and silence in between reads as the message having gone
// nowhere. When the real line arrives (the message.user event the daemon
// writes at that moment) the placeholder is removed, so the transcript ends
// up with one entry per message rather than two, and matches what a reload
// would show.
//
// Two shapes, because the two waits mean different things. Sending into a
// running turn is worth explaining — the model picks it up at its next
// step, not now. An ordinary prompt is not: it is going to be answered, so
// it is drawn as the user line it is about to become, just dimmed until
// the daemon confirms it. Before this the ordinary case drew nothing at
// all, and a prompt typed into an idle session sat invisible until the
// model started work on it.
//
// Each one also keeps what the daemon has said about its send, for a stop
// to go by (see abandonPendingUsers): took is 'awaited' until the answer
// comes, then 'at' (taken when the log's last seq was at), 'none' (taken,
// and no seq said), or 'queued' (refused as busy, and held in this page's
// queue). heldBy is the seq of the latest stop that came while the answer
// was on its way.
const sentPlaceholders = new Map(); // text -> [parts]

export function appendPendingUser(text, midTurn = false, images = []) {
  // A mid-turn send is a note, not a turn: it is one line of explanation
  // about when the model will see this, and giving it a turn separator
  // would announce a boundary that the transcript does not have there.
  const parts = midTurn
    ? { div: appendDiv('msg-tool', `[sent — the model will pick this up at its next step] ${text}`) }
    : appendUserBlock(text, true, images);
  parts.text = text;
  parts.took = 'awaited';
  parts.at = 0;
  parts.heldBy = 0;
  const list = sentPlaceholders.get(text) || [];
  list.push(parts);
  sentPlaceholders.set(text, list);
  // Sending is a deliberate act, and the answer is going to arrive at the
  // bottom. Somebody who had scrolled up to re-read something and then
  // typed wants to watch the reply, not stay where they were.
  scrollToBottom();
  return parts;
}

// resolvePendingUser removes the oldest placeholder for text.
//
// seq is the message's own, 0 when it has none. A placeholder whose send
// the daemon took when the log had already reached seq is not that
// message's: its own is written after it was taken. A backlog replayed on
// a reconnect brings such a message, another client's with the same words.
// A placeholder whose answer has not come yet cannot be told apart that
// way, so of two sends of the same words waiting for their answers, a
// message can resolve the one it is not.
export function resolvePendingUser(text, seq = 0) {
  const list = sentPlaceholders.get(text);
  if (!list || list.length === 0) return;
  // Oldest first: the same text can be sent twice, and each send owns one
  // placeholder.
  const i = list.findIndex((p) => !(seq > 0 && p.took === 'at' && p.at >= seq));
  if (i < 0) return;
  const [parts] = list.splice(i, 1);
  if (list.length === 0) sentPlaceholders.delete(text);
  // Both halves, or the separator outlives the prompt it announced and
  // the transcript grows a boundary with nothing after it.
  if (parts.sep) parts.sep.remove();
  parts.div.remove();
}

// abandonPendingUsers answers a stopped turn: a prompt still showing as
// sent that was in the queue the daemon has just dropped was never handed
// to the model.
//
// stop is the seq of the stop's event, 0 for a turn lost with no event.
// The daemon writes a stop after it took every message the stop drops,
// and before it takes one for a turn that begins after it. So a
// placeholder whose send was taken at or after stop is not one it
// dropped: the daemon started the next turn for it, or handed it to that
// turn, and its message.user resolves the placeholder as usual. One whose
// send has no answer yet is held until the answer comes (noteReceipt).
// With no seq to go by, from either side, every placeholder is taken as
// dropped.
//
// Rewritten rather than removed. What is on screen is text somebody
// typed, and taking it away silently is the other half of the same
// fault — they would be left knowing neither that it was discarded nor
// what it said. The line keeps the words and stops claiming they went
// anywhere.
export function abandonPendingUsers(stop = 0) {
  for (const [text, list] of sentPlaceholders) {
    const kept = list.filter((parts) => {
      if (stop > 0 && parts.took === 'at' && parts.at >= stop) return true;
      if (stop > 0 && parts.took === 'awaited') {
        parts.heldBy = Math.max(parts.heldBy, stop);
        return true;
      }
      markNotSent(parts);
      return false;
    });
    if (kept.length > 0) sentPlaceholders.set(text, kept);
    else sentPlaceholders.delete(text);
  }
}

function markNotSent(parts) {
  parts.notSent = true;
  // The separator announced a turn boundary that never happened.
  if (parts.sep) parts.sep.remove();
  parts.div.className = 'msg-tool';
  parts.div.textContent = `[not sent — the turn was stopped before the model saw this] ${parts.text}`;
}

// noteReceipt records what the daemon said about the send parts stands
// for: reply is its 202 body. A placeholder a stop held while the answer
// was on its way is decided here: a send taken before that stop was in
// the queue it dropped.
export function noteReceipt(parts, reply) {
  const list = sentPlaceholders.get(parts.text);
  const i = list ? list.indexOf(parts) : -1;
  // Resolved or rewritten already: there is nothing left to decide.
  if (i < 0) return;
  const at = reply && typeof reply.seq === 'number' ? reply.seq : null;
  parts.took = at === null ? 'none' : 'at';
  parts.at = at ?? 0;
  if (parts.heldBy > 0 && !(at !== null && at >= parts.heldBy)) {
    list.splice(i, 1);
    if (list.length === 0) sentPlaceholders.delete(parts.text);
    markNotSent(parts);
  }
}

// queueRefused answers a send refused as busy, which goes into this
// page's queue to be sent again, and reports whether the caller is to
// queue it. The daemon does not have it, so the next stop takes it as
// dropped, as it takes the queue. Except one a stop held while the
// refusal was on its way: it would have been in the queue that stop
// cleared, so it goes the way the queue went, marked as never sent, and
// is not queued. One already marked (a lost turn) is not queued either.
export function queueRefused(parts) {
  if (parts.notSent) return false;
  const list = sentPlaceholders.get(parts.text);
  const i = list ? list.indexOf(parts) : -1;
  if (i < 0) return true;
  if (parts.heldBy > 0) {
    list.splice(i, 1);
    if (list.length === 0) sentPlaceholders.delete(parts.text);
    markNotSent(parts);
    return false;
  }
  parts.took = 'queued';
  parts.at = 0;
  return true;
}

// abandonQueued answers this page emptying its own queue (Esc): what was
// in it was never sent. A stop's event, when one follows, finds these
// lines already marked.
export function abandonQueued() {
  for (const [text, list] of sentPlaceholders) {
    const kept = list.filter((parts) => {
      if (parts.took !== 'queued') return true;
      markNotSent(parts);
      return false;
    });
    if (kept.length > 0) sentPlaceholders.set(text, kept);
    else sentPlaceholders.delete(text);
  }
}

// dropPendingUser removes the placeholder of a send that failed: its own,
// not the oldest with its words, which can stand for a send the daemon
// took.
export function dropPendingUser(parts) {
  const list = sentPlaceholders.get(parts.text);
  const i = list ? list.indexOf(parts) : -1;
  if (i < 0) return;
  list.splice(i, 1);
  if (list.length === 0) sentPlaceholders.delete(parts.text);
  if (parts.sep) parts.sep.remove();
  parts.div.remove();
}

// resendQueued finds the placeholder of a prompt this page's queue is
// sending again, and marks it as waiting for its answer once more. The
// oldest queued one with the text: the queue sends in the order it took
// them, and two queued sends of the same words stand for the same thing.
export function resendQueued(text) {
  const list = sentPlaceholders.get(text) || [];
  const parts = list.find((p) => p.took === 'queued');
  if (!parts) return null;
  parts.took = 'awaited';
  parts.heldBy = 0;
  return parts;
}

// Moving between your own turns.
//
// The separator and the rule make a turn findable by eye; this is the
// same job done by keyboard, and on a session with fifty turns in it,
// it is the one that actually gets used. Alt+Up / Alt+Down, bound in
// main.js.
//
// The elements are read out of the DOM on each call rather than kept in
// a list, because the DOM is already the record: a session switch
// replaces the transcript wholesale, a pending prompt is removed when
// the real one lands, and a list maintained beside all that is a second
// copy waiting to disagree with the first.
export function jumpToTurn(direction) {
  const turns = loadedTurns();
  const top = transcriptEl.scrollTop;

  // Which turn comes next. Three cases, in this order.
  //
  // The view has not moved since the last jump: the walk goes on from the
  // turn that jump landed on. Measured from the position alone, a turn
  // near the end, which the browser cannot scroll to the top, reads as
  // still being the turn before it, and "next" came back to the same turn
  // every time.
  //
  // Up: the nearest turn that starts above the top of the view, which is
  // the prompt of the turn being read when the view is inside it. Taking
  // "the turn the view is on" and stepping back from it skipped that
  // prompt, and from the end of a long answer the first press went past
  // the prompt just sent. At the bottom of the transcript the newest
  // prompt is the first stop wherever it sits on the screen: that is the
  // prompt just sent, and the one a reader at the end means by "back".
  //
  // Down: the first turn that starts below the top of the view, and
  // nothing at the bottom, which is the end of the conversation however
  // many turns near it start below the top.
  //
  // A few pixels of slack either way, so a turn scrolled exactly into
  // place counts as the one the view is at.
  const landed = lastLanding && Math.abs(top - lastLanding.scrollTop) <= 1
    ? turns.findIndex((t) => t.msg === lastLanding.msg)
    : -1;
  let next = -1;
  if (landed >= 0) {
    next = landed + direction;
  } else if (direction < 0) {
    const atEnd = follower.atBottom();
    for (let i = turns.length - 1; i >= 0; i--) {
      const d = turns[i].top - top;
      if (d < -4 || (atEnd && d > 4)) { next = i; break; }
    }
  } else if (!follower.atBottom()) {
    next = turns.findIndex((t) => t.top > top + 4);
  }

  if (direction < 0 && next < 0) return loadEarlierTurns(turns);
  if (next < 0 || next >= turns.length) {
    // Past the last prompt is the end of the conversation, where a walk
    // back through it started, and following the output again. Said
    // also when the view is at the bottom already, after a landing near
    // the end left it there held: there it is the following that comes
    // back.
    if (direction > 0 && (lastLanding || !follower.atBottom())) {
      scrollToBottom();
      return true;
    }
    return false;
  }
  landOn(turns, next);
  return true;
}

// loadedTurns are the prompts in the page, each with the position the view
// is scrolled to for it: the separator above the prompt, when there is one.
// The separator is what the view is scrolled to, so the boundary lands on
// screen rather than just above it, and it is therefore also what "which
// turn am I on" has to be measured against. Measuring the position against
// the prompt while scrolling to the separator was an off-by-one that only
// showed up in use.
function loadedTurns() {
  const offsetOf = (el) => el.offsetTop - transcriptEl.offsetTop;
  return Array.from(transcriptEl.querySelectorAll('.msg-user'), (msg) => {
    const prev = msg.previousElementSibling;
    const sep = prev && prev.className && prev.className.split(' ').includes('turn-sep') ? prev : msg;
    return { msg, top: offsetOf(sep) };
  });
}

// earlierLoader is what showEarlierBanner was given: the request for the
// part of the conversation a long one opens without. Kept so that a walk
// back which runs out of loaded turns asks for it, as the banner's button
// does, instead of stopping at the oldest loaded prompt with nothing to
// say why. A long or re-opened session holds only the last few hundred
// events, which can be as few as three prompts.
let earlierLoader = null;

// loadEarlierTurns asks for the whole conversation when there is more of it
// than the page holds, and has the walk land on the turn before the oldest
// one loaded once it is drawn. It passes the oldest loaded prompt's event
// sequence, which survives the redraw where the element does not, or 0
// when no prompt is loaded at all.
function loadEarlierTurns(turns) {
  if (!earlierLoader || !transcriptEl.querySelector('.msg-earlier')) return false;
  const oldest = turns.length > 0 ? Number(turns[0].msg.dataset.seq) : 0;
  earlierLoader(oldest > 0 ? oldest : 0);
  return true;
}

// landBeforeSeq lands on the last prompt logged before sequence seq: the
// end of a walk back that had to load the rest of the conversation first.
// With none before it, the prompt the walk was on was the first one, and
// the walk stays on it rather than being left at the bottom, where the
// redraw put the view; with no prompt at all, the view goes to the start.
export function landBeforeSeq(seq) {
  const turns = loadedTurns();
  let at = -1;
  let same = -1;
  for (let i = 0; i < turns.length; i++) {
    const s = Number(turns[i].msg.dataset.seq);
    if (s > 0 && s < seq) at = i;
    if (s === seq) same = i;
  }
  if (at < 0) at = same >= 0 ? same : (turns.length > 0 ? 0 : -1);
  if (at < 0) {
    lastLanding = null;
    transcriptEl.scrollTop = 0;
    follower.hold();
    return false;
  }
  landOn(turns, at);
  return true;
}

// landOn scrolls turn i to the top of the view, holds the view there
// against output arriving below, and says where the reader landed.
function landOn(turns, i) {
  transcriptEl.scrollTop = turns[i].top;
  lastLanding = { msg: turns[i].msg, scrollTop: transcriptEl.scrollTop };
  follower.hold();

  // Say where the reader landed, on exactly one turn. Clearing every
  // other one first is not tidiness: the class outlives its animation, so
  // walking ten turns left ten of them marked as "here".
  //
  // Re-triggered by removing the class and forcing a reflow, or jumping
  // to the same turn twice would animate once and then look broken.
  const target = turns[i].msg;
  for (const t of turns) t.msg.classList.remove('landed');
  void target.offsetWidth;
  target.classList.add('landed');
}
export function appendTool(text) { return appendDiv('msg-tool', text); }
// The model stopping a turn to ask the person something (ask_user). A tool
// line in every respect (muted, italic, pre-wrap) except its size, which is
// the answer's: see "#transcript .msg-ask" in style.css. The class goes on
// before the line is inserted, so the scroll follower measures and scrolls
// with the height the line will keep.
export function appendAsk(text) { return appendDiv('msg-tool msg-ask', text); }

// The last line of a model question's record: what it invites while the
// box takes the answer, and what it says once nobody will.
export const askReplyHint = '  (reply in the box below, in your own words or with a number)';
export const askLeftHint = '  (left unanswered)';

// askLines holds, by id, the line of each model question drawn inviting a
// reply, until the question is done with, so it can be made to say it was
// left unanswered rather than go on inviting a reply nobody will take.
// More than one: an answer to an older question can still be on its way
// when a newer one is asked. Emptied with the transcript.
const askLines = new Map();

export function noteAskLine(id, el) { askLines.set(id, el); }

export function forgetAskLine(id) { askLines.delete(id); }

export function askLineIds() { return [...askLines.keys()]; }

// leaveAskUnanswered rewrites the line of question id, drawn inviting a
// reply, to say it was left unanswered. A line drawn any other way, or a
// question this page holds no line for, is left alone.
export function leaveAskUnanswered(id) {
  const el = askLines.get(id);
  if (!el) return;
  askLines.delete(id);
  if (!el.textContent.endsWith(askReplyHint)) return;
  change(() => { el.textContent = el.textContent.slice(0, -askReplyHint.length) + askLeftHint; });
}
export function appendError(err) { return appendDiv('msg-error', 'Error: ' + String(err)); }

// showEarlierBanner puts a line at the very top of the transcript saying
// that what is on screen does not start at the beginning, with the control
// that fetches the rest.
//
// It exists because the transcript opens at its end — a long conversation
// would otherwise spend its first second rendering thousands of messages
// nobody asked to see — and until now that cut was silent and permanent:
// the browser asked for a tail, drew it, and had no way to ever ask for
// anything before it. The conversation was whole on disk and unreachable
// from here.
//
// Inserted rather than appended, and it is the one thing in this file that
// goes to the top. Scroll position is left alone: the reader is at the
// bottom looking at the newest message, and yanking them upward to show
// them a notice would be worse than the notice is worth.
export function showEarlierBanner(onOpen) {
  earlierLoader = onOpen;
  if (transcriptEl.querySelector('.msg-earlier')) return;
  const div = document.createElement('div');
  div.className = 'msg-earlier';
  const label = document.createElement('span');
  label.textContent = 'Showing the end of this conversation.';
  const button = document.createElement('button');
  button.type = 'button';
  button.className = 'earlier-btn';
  button.textContent = 'Load the whole conversation';
  button.addEventListener('click', () => onOpen());
  div.appendChild(label);
  div.appendChild(button);
  transcriptEl.insertBefore(div, transcriptEl.firstChild);
}

// appendToolLines renders a client-side command's multi-line reply (e.g.
// /help, /agent) as one bubble with <br> breaks between lines — the one
// place that still needs literal markup, since textContent would collapse
// the newlines into a single unreadable line. text is a plain string built
// entirely from data already safe to display verbatim (the caller is
// responsible for that, same as it always was for HELP_TEXT and friends).
export function appendToolLines(lines) {
  const div = document.createElement('div');
  div.className = 'msg-tool';
  lines.forEach((line, i) => {
    if (i > 0) div.appendChild(document.createElement('br'));
    div.appendChild(document.createTextNode(line));
  });
  change(() => transcriptEl.appendChild(div));
  return div;
}

// Tool calls in the transcript.
//
// These used to show only as a name in the status bar, which vanished the
// moment the tool finished. A turn that spends minutes in tools therefore
// produced a transcript that said nothing at all while it ran and nothing
// afterwards about what it had done — the report was a blinking light and
// no output. One line per call, written when the call starts and completed
// when it ends, is the missing half of "show me what is happening".
//
// One line, not the output: a file read is thousands of lines and would
// bury the conversation. The full arguments and result are one click away
// on the row itself.
const ARG_KEYS = ['command', 'path', 'file_path', 'pattern', 'query', 'url', 'name', 'prompt', 'description'];

// summarizeInput picks the one value worth showing beside a tool's name —
// the command for bash, the path for a file read. Falls back to the first
// string in the object, then to the raw JSON, so an unknown tool (an MCP
// server's, say) still says something rather than nothing.
export function summarizeInput(inputJSON) {
  let obj;
  try { obj = JSON.parse(inputJSON || '{}'); } catch { return oneLine(inputJSON || ''); }
  if (!obj || typeof obj !== 'object') return oneLine(String(obj ?? ''));
  for (const k of ARG_KEYS) {
    if (typeof obj[k] === 'string' && obj[k]) return oneLine(obj[k]);
  }
  for (const v of Object.values(obj)) {
    if (typeof v === 'string' && v) return oneLine(v);
  }
  const keys = Object.keys(obj);
  return keys.length ? oneLine(JSON.stringify(obj)) : '';
}

function oneLine(s) {
  const flat = s.replace(/\s+/g, ' ').trim();
  return flat.length > 140 ? flat.slice(0, 139) + '…' : flat;
}

export function appendToolCall(toolUseID, name, inputJSON) {
  const row = document.createElement('div');
  row.className = 'msg-toolcall running';

  const head = document.createElement('div');
  head.className = 'head';

  const marker = document.createElement('span');
  marker.className = 'marker';
  marker.textContent = '▸';
  head.appendChild(marker);

  const nameEl = document.createElement('span');
  nameEl.className = 'name';
  nameEl.textContent = name || 'tool';
  head.appendChild(nameEl);

  const argEl = document.createElement('span');
  argEl.className = 'arg';
  argEl.textContent = summarizeInput(inputJSON);
  head.appendChild(argEl);

  const stateEl = document.createElement('span');
  stateEl.className = 'state';
  stateEl.textContent = 'running…';
  head.appendChild(stateEl);

  // The full arguments are available from the start; the result is added
  // to the same block when the call ends.
  const detail = document.createElement('pre');
  detail.className = 'detail';
  detail.hidden = true;
  detail.textContent = prettyJSON(inputJSON);

  head.title = 'click to show the full arguments and result';
  head.addEventListener('click', () => {
    detail.hidden = !detail.hidden;
    const diff = row.querySelector('.todiff');
    if (diff) diff.hidden = detail.hidden;
  });

  row.appendChild(head);
  row.appendChild(detail);
  change(() => transcriptEl.appendChild(row));
  // name and inputJSON stay on the entry so finishToolCall can build
  // the diff then: tool.end carries the same input, but keying the
  // diff on what the call started with keeps one source — the row —
  // rather than trusting two events to agree.
  session.toolRows.set(toolUseID, { row, stateEl, marker, detail, name, inputJSON });
  return row;
}

// appendDiff draws the before/after rows editDiffForTool computed for a
// finished edit or write_file: removed lines marked, added lines
// marked, collapsed like the detail block itself so a fifty-line change
// does not push the conversation off the screen. Every row is a
// textContent node — never HTML — because a diff is file content, the
// most attacker-influenced text this page draws.
function appendDiff(row, rows) {
  const wrap = document.createElement('div');
  wrap.className = 'todiff';
  wrap.hidden = true;
  const shown = rows.slice(0, diffMaxRenderLines);
  for (const r of shown) {
    const line = document.createElement('div');
    // A gap is the count of shared lines between two changes, drawn like
    // the count under the cut: not a line of the file.
    if (r.kind === 'gap') {
      line.className = 'diff-more';
      line.textContent = r.text;
      wrap.appendChild(line);
      continue;
    }
    line.className = r.kind === 'del' ? 'diff-del' : r.kind === 'add' ? 'diff-add' : 'diff-ctx';
    line.textContent = (r.kind === 'del' ? '- ' : r.kind === 'add' ? '+ ' : '  ') + r.text;
    wrap.appendChild(line);
  }
  // Capped, not dropped: the count says how much is behind the cut, the
  // way the detail block's line count does for long results.
  if (rows.length > shown.length) {
    const more = document.createElement('div');
    more.className = 'diff-more';
    more.textContent = `… (${rows.length - shown.length} more diff lines, not shown)`;
    wrap.appendChild(more);
  }
  row.appendChild(wrap);
  return wrap;
}

export function finishToolCall(toolUseID, content, isError, snapshot, before) {
  const entry = session.toolRows.get(toolUseID);
  if (!entry) return;
  session.toolRows.delete(toolUseID);
  const { row, stateEl, marker, detail, name, inputJSON } = entry;
  row.classList.remove('running');
  row.classList.toggle('failed', !!isError);
  marker.textContent = isError ? '✗' : '✓';
  const text = String(content ?? '');
  // A failed call changed nothing, so there is nothing to diff — and a
  // call whose input is gone or unparseable gets no diff rather than a
  // wrong one.
  const rows = !isError ? editDiffForTool(name, inputJSON, text, before) : null;
  change(() => {
    stateEl.textContent = isError ? 'failed' : resultSize(text);
    detail.textContent = `${detail.textContent}\n\n${text}`;
    if (rows && rows.length > 0) appendDiff(row, rows);
    if (snapshot) appendSnapshot(row, snapshot);
  });
}

// snapshotURL is where the daemon serves a capture the browser tool saved,
// by its file name: the daemon finds it in the conversation's own
// snapshot directory and serves nothing else.
export function snapshotURL(sessionID, path) {
  const name = String(path).split(/[\\/]/).pop();
  return `/api/sessions/${encodeURIComponent(sessionID)}/snapshots/${encodeURIComponent(name)}`;
}

// appendSnapshot shows a capture under the call that took it, so the
// person sees what the model saw, now and when the conversation is opened
// again. Shown, not folded into the call's detail: it is the point of the
// call.
//
// A snapshot is kept for snapshot_max_age_days (30 unless set), so an old
// conversation's are gone: the place says so rather than showing a
// broken image.
function appendSnapshot(row, path) {
  const img = document.createElement('img');
  img.className = 'tool-snapshot';
  img.alt = 'browser snapshot';
  img.addEventListener('error', () => {
    const gone = document.createElement('div');
    gone.className = 'tool-snapshot-gone';
    gone.textContent = 'This snapshot is no longer kept: snapshots are removed after snapshot_max_age_days (30 days unless set).';
    const parent = img.parentNode;
    if (!parent) return;
    parent.insertBefore(gone, img);
    img.remove();
  });
  img.setAttribute('src', snapshotURL(session.sessionID, path));
  row.appendChild(img);
}

// abandonRunningToolCalls closes out every row still spinning.
//
// Cancelling a turn stops the tool call where it is, and the daemon emits
// no tool.end for it — nothing ran to completion, so there is no result
// to report. The rows were left spinning under the "[cancelled]" line
// forever, and their entries leaked until the session was switched.
export function abandonRunningToolCalls(why) {
  for (const [id, entry] of session.toolRows) {
    const { row, stateEl, marker } = entry;
    row.classList.remove('running');
    marker.textContent = '–';
    stateEl.textContent = why;
    session.toolRows.delete(id);
  }
}

// resultSize describes a tool result without showing it: a short one is
// worth reading inline, a long one is better summed up by its size than
// by its first line taken out of context.
function resultSize(text) {
  if (!text) return 'done';
  const lines = text.split('\n');
  if (lines.length === 1 && text.length <= 60) return text;
  return `${lines.length} line${lines.length === 1 ? '' : 's'}`;
}

export function prettyJSON(s) {
  try { return JSON.stringify(JSON.parse(s || '{}'), null, 2); } catch { return String(s || ''); }
}

export function appendModelText(text) {
  if (!session.currentModelEl) {
    session.currentModelEl = document.createElement('div');
    session.currentModelEl.className = 'msg-model';
    transcriptEl.appendChild(session.currentModelEl);
    session.currentModelBuffer = '';
  }
  changeQuietly(() => {
    session.currentModelBuffer += text;
    session.currentModelEl.innerHTML = renderMarkdown(session.currentModelBuffer);
  });
}

// endModelText closes off one model message. text is the whole reply, as
// the daemon recorded it.
//
// Passing it matters on replay. A conversation being re-opened does not
// receive the deltas of replies that already finished — they are the same
// characters as the message.part.end that follows them, and sending both
// meant the client re-rendered markdown once per fragment for text it was
// about to replace, and meant a "last 400 events" window could be filled
// entirely by one long answer. So on replay this is the only place the
// text arrives, and it has to be drawn here.
// It is also authoritative while a reply is open, and is written over
// whatever the deltas drew. Closing without redrawing was a defect: an
// SSE reconnect resumes from the last id this page saw, so a reconnect
// in the middle of a reply means the fragments sent while it was away
// are never replayed, and what is on screen is the reply with a hole in
// it. The daemon has the whole thing and sends it here, so there is
// never a reason to keep the fragments. When nothing was missed this
// redraws the same characters.
export function endModelText(text) {
  if (text && session.currentModelEl) {
    const el = session.currentModelEl;
    change(() => {
      session.currentModelBuffer = text;
      el.innerHTML = renderMarkdown(text);
    });
  } else if (text) {
    appendModelText(text);
  }
  session.currentModelEl = null;
  session.currentModelBuffer = '';
}

// appendReview draws one round of a debate: what the reviewing agent
// said about this session's work.
//
// Its own shape rather than a model message or a user one, because in a
// two-agent conversation the one thing a reader must never have to guess
// is which of them is talking. The header names the agent, its model, the
// round and the verdict; the body is rendered as markdown like any other
// model output, since that is what it is.
export function appendReview(d) {
  const wrap = document.createElement('div');
  wrap.className = 'msg-review' + (d.approved ? ' approved' : '');

  const head = document.createElement('div');
  head.className = 'head';
  const who = d.reviewer || 'reviewer';
  const model = d.model ? ` (${d.model})` : '';
  head.textContent = `${who}${model} · round ${d.round || 0}/${d.rounds || 0} · ` +
    (d.approved ? 'approved' : 'changes requested');
  wrap.appendChild(head);

  const body = document.createElement('div');
  body.className = 'body msg-model';
  body.innerHTML = renderMarkdown(String(d.text || ''));
  wrap.appendChild(body);

  change(() => transcriptEl.appendChild(wrap));
  return wrap;
}

// The model's reasoning, while it happens.
//
// Its own block, muted, and deliberately not part of the answer: it is
// the working, not the conclusion, and a reader scrolling back wants the
// conclusion. The plain block is never replayed — the daemon broadcasts
// its deltas and logs none of them — so what is on screen is what this
// page watched arrive. A fold block is the exception: the daemon logs it
// whole when it ends (thinking.block), so a reload draws it again.
//
// Two drawings. The plain one is the text in a muted block, and is what
// every model gets. A muse model's stream arrives marked "fold" (the
// daemon's fold_thinking switch, applied to that family only), and gets
// a block of its own instead: a header saying Thinking with its running
// time, the text under it held to a few lines while it streams, and the
// whole folded to the header once the answer starts. Muse reasons at
// length before every answer, often by restating the question, and the
// plain block of that sitting open above the reply read as its first
// half.
let thinkingEl = null;
let thinkingBuffer = '';
// The fold block streaming now, or null: { wrap, head, marker, label,
// time, body, since, buffer, stick, timer }.
let thinkingFold = null;
// skipFoldDeltas drops reasoning deltas after a block was drawn from the
// log with none streaming. A page that connects just as a block ends
// gets the logged block from the backlog and then that same block's last
// deltas from the live queue, which would otherwise open it a second
// time. Cleared by the block's own end, or by anything that begins the
// next message (every caller of foldThinking).
let skipFoldDeltas = false;

export function appendThinking(text, fold) {
  // The switch is read here rather than at the event handler, so the
  // deltas still arrive and are simply not painted: turning it back on
  // mid-turn then shows the rest of the reasoning instead of nothing
  // until the next turn.
  if (!app.showThinking) return;
  if (fold) {
    appendFoldedThinking(text);
    return;
  }
  // A plain delta while a fold block is still open is the next request
  // going to a model the fold does not apply to, with nothing having
  // closed the block: close it, and draw this one the plain way.
  foldThinking(0);
  if (!thinkingEl) {
    thinkingEl = document.createElement('div');
    thinkingEl.className = 'msg-thinking';
    thinkingBuffer = '';
    change(() => transcriptEl.appendChild(thinkingEl));
  }
  changeQuietly(() => {
    thinkingBuffer += text;
    thinkingEl.textContent = thinkingBuffer;
  });
}

// endThinking closes the block the daemon says has ended. elapsedMs is
// the daemon's time from the block's first delta to its end.
export function endThinking(elapsedMs) {
  foldThinking(elapsedMs);
  skipFoldDeltas = false;
  thinkingEl = null;
  thinkingBuffer = '';
}

// foldThinking folds the block streaming now, if there is one. Called
// with no time when the block ended without saying so — the answer
// started, a tool ran, the turn stopped — and then this page's own
// clock is the next best figure.
//
// Quietly, as far as an open find bar is concerned: folding changes what
// shows, not what the conversation says, and telling the bar made it land
// on its current match again, which opened what had just been folded.
export function foldThinking(elapsedMs) {
  skipFoldDeltas = false;
  const f = thinkingFold;
  if (!f) return;
  thinkingFold = null;
  clearInterval(f.timer);
  const ms = elapsedMs > 0 ? elapsedMs : Date.now() - f.since;
  changeQuietly(() => {
    f.wrap.classList.remove('live');
    f.label.textContent = 'Thought for';
    f.time.textContent = formatThinkingTime(ms);
    setThinkingOpen(f, false);
  });
}

function appendFoldedThinking(text) {
  if (skipFoldDeltas) return;
  // A plain block still open is the next request's reasoning being
  // marked for folding where the last one was not.
  thinkingEl = null;
  if (!thinkingFold) {
    // Not opened on whitespace alone: a block whose reasoning is a
    // couple of newlines would be a header over nothing.
    if (!text.trim()) return;
    thinkingFold = startFoldedThinking();
  }
  const f = thinkingFold;
  changeQuietly(() => {
    f.buffer += text;
    drawThinkingBody(f);
    f.time.textContent = formatThinkingTime(Date.now() - f.since);
    // The body is held to a few lines while it streams, and follows its
    // own end the way the transcript follows the reply: unless the
    // reader has scrolled up inside it to read something.
    if (f.stick) f.body.scrollTop = f.body.scrollHeight;
  });
}

// settleThinkingBlock takes a fold block as the log keeps it
// (thinking.block): the whole text and the daemon's time. With a block
// streaming, that block is the one it is: its text is replaced by the
// record's, which is whole where the deltas may have missed some across
// a reconnect, and it folds. With none, it is a replay, and the block is
// drawn folded where it was.
export function settleThinkingBlock(text, elapsedMs) {
  const said = typeof text === 'string' ? text : '';
  const f = thinkingFold;
  if (f) {
    if (said.trim()) {
      f.buffer = said;
      changeQuietly(() => drawThinkingBody(f));
    }
    foldThinking(elapsedMs);
    return;
  }
  if (!app.showThinking || !said.trim()) return;
  skipFoldDeltas = true;
  const done = buildFoldedThinking(false);
  done.buffer = said;
  drawThinkingBody(done);
  done.label.textContent = 'Thought for';
  done.time.textContent = formatThinkingTime(elapsedMs > 0 ? elapsedMs : 0);
  setThinkingOpen(done, false);
  placeThinking(done.wrap);
}

// hasLiveThinking reports whether a fold block is still streaming, for
// the check that asks after a reconnect whether its turn is still
// running.
export function hasLiveThinking() {
  return thinkingFold !== null;
}

function startFoldedThinking() {
  const f = buildFoldedThinking(true);
  setThinkingOpen(f, true);
  // The clock runs between deltas too: a model can pause mid-thought for
  // longer than a second, and a time that stops then reads as a block
  // that has stopped.
  f.timer = setInterval(() => {
    if (thinkingFold !== f) {
      clearInterval(f.timer);
      return;
    }
    f.time.textContent = formatThinkingTime(Date.now() - f.since);
  }, 1000);
  placeThinking(f.wrap);
  return f;
}

// placeThinking puts a block in front of an answer that has already
// started, which is where reasoning sits in the message, and where the
// TUI puts it: the rest of that answer goes on writing into the element
// below the block.
function placeThinking(wrap) {
  const answer = session.currentModelEl;
  change(() => {
    if (answer && answer.parentNode === transcriptEl) transcriptEl.insertBefore(wrap, answer);
    else transcriptEl.appendChild(wrap);
  });
}

// buildFoldedThinking makes the element of a fold block, streaming or
// finished, without placing it.
function buildFoldedThinking(live) {
  const wrap = document.createElement('div');
  wrap.className = live ? 'msg-thinking fold live' : 'msg-thinking fold';

  // A button, so the header is reachable and operable from the keyboard
  // and says to a screen reader whether the text under it is showing.
  const head = document.createElement('button');
  head.type = 'button';
  head.className = 'head';
  const marker = document.createElement('span');
  marker.className = 'marker';
  const label = document.createElement('span');
  label.className = 'label';
  label.textContent = 'Thinking';
  const time = document.createElement('span');
  time.className = 'time';
  time.textContent = formatThinkingTime(0);
  head.appendChild(marker);
  head.appendChild(label);
  head.appendChild(time);

  // msg-model, as a debate round's body is: the reasoning is the model's
  // markdown too, and is styled as the answer's is.
  const body = document.createElement('div');
  body.className = 'body msg-model';

  const f = { wrap, head, marker, label, time, body, since: Date.now(), buffer: '', stick: true, timer: null };
  body.addEventListener('scroll', () => {
    f.stick = body.scrollHeight - body.scrollTop - body.clientHeight < 8;
  });
  // Quietly, like a tool row's toggle: a click is the reader choosing
  // what shows, and an open find bar told about it would land on its
  // current match again and open whatever that is inside.
  head.addEventListener('click', () => {
    changeQuietly(() => setThinkingOpen(f, body.hidden));
  });
  // A find landing on a match inside the folded text opens it through
  // here, so the header says open when the text is showing.
  body.reveal = () => setThinkingOpen(f, true);

  wrap.appendChild(head);
  wrap.appendChild(body);
  return f;
}

// drawThinkingBody draws a fold block's text as markdown, the whole
// buffer each time, as the answer is drawn while it streams. Reasoning is
// written in markdown as often as the answer is, and drawn as text its
// lists and headings read as stray symbols once the block is opened.
function drawThinkingBody(f) {
  f.body.innerHTML = renderMarkdown(f.buffer);
}

// setThinkingOpen shows or hides a fold block's text. Read back from the
// body's own hidden flag on every click rather than kept beside it, so
// the click always does the opposite of what the reader sees.
function setThinkingOpen(f, open) {
  f.body.hidden = !open;
  f.marker.textContent = open ? '▾' : '▸';
  f.head.setAttribute('aria-expanded', open ? 'true' : 'false');
  f.head.title = open ? 'click to fold the reasoning' : 'click to show the reasoning';
}

// formatThinkingTime says a duration the way the TUI's busy line does:
// whole seconds, then minutes, then hours.
function formatThinkingTime(ms) {
  const total = Math.max(0, Math.floor(ms / 1000));
  const h = Math.floor(total / 3600);
  const min = Math.floor(total / 60) % 60;
  const sec = total % 60;
  if (h > 0) return `${h}h${min}m${sec}s`;
  return min > 0 ? `${min}m${sec}s` : `${sec}s`;
}

export function clearTranscript() {
  thinkingEl = null;
  thinkingBuffer = '';
  if (thinkingFold) clearInterval(thinkingFold.timer);
  thinkingFold = null;
  skipFoldDeltas = false;
  // The find bar's matches were in the conversation being replaced, and
  // a bar left open over a different one counts hits nobody searched for.
  closeFind();
  transcriptEl.innerHTML = '';
  askLines.clear();
  // A different conversation, drawn from the bottom up. Carrying the
  // previous one's scrolled-up state over would open a session showing
  // its middle.
  scrollToBottom();
  session.currentModelEl = null;
  session.currentModelBuffer = '';
  // The rows these pointed at are gone with the innerHTML above; holding
  // them would leave finishToolCall or resolvePendingUser writing into
  // detached nodes.
  session.toolRows.clear();
  sentPlaceholders.clear();
}
