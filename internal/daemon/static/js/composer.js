import { inputEl, centerEl, sendBtn, commDotEl } from './dom.js';
import { app, session, turnInFlight, tasksInFlight, historyLimit, returnToDraft, historySeq, noteHistorySeq } from './state.js';
import * as apiClient from './api.js';
import { appendTool, appendError, appendPendingUser, dropPendingUser, noteReceipt, queueRefused, abandonQueued, resendQueued, leaveAskUnanswered, forgetAskLine } from './transcript.js';
import { renderStatusBar } from './render.js';
import { isPlainPrompt, tryLocalCommand } from './commands.js';
import { appsPickerFilter } from './apps.js';
import { resetCompletion } from './complete.js';

const defaultInputPlaceholder = inputEl.placeholder;

// Locks the prompt box while a permission request is pending, so a typed
// reply can never silently land in promptQueue instead of answering the
// modal above — `waiting` stays true for the whole time the daemon is
// blocked on that decision, which is otherwise indistinguishable from
// "the model is still working" from this client's point of view.
export function setInputLocked(locked, hint) {
  inputEl.disabled = locked;
  sendBtn.disabled = locked;
  inputEl.placeholder = locked ? hint : defaultInputPlaceholder;
}

// renderCommDot draws the four-state light left of the status text: gray
// when there's no live event stream to the daemon (so no path to the
// model), solid green when there is, blinking green while work is
// actually happening, and solid amber when the work has stopped and is
// waiting for an answer from you.
//
// Amber is checked first and overrides the blink, because a permission
// request is raised from inside a turn and the turn stays open while the
// question sits there: both are true, and the one worth drawing is the
// one the person can act on. It is also the only steady amber light in
// the product, which is what makes it mean something on sight.
//
// "Work" is a turn OR a background task. A task deliberately outlives the
// turn that launched it and holds no turn slot, so a conversation with
// four agents still working reported itself idle the moment the launching
// turn ended.
//
// "Running" is turnInFlight(), not session.waiting: this light and the one
// on the session's row in the left panel report the same turn, and they
// have to agree. The panel reads the daemon's busy flag, so anything that
// left session.waiting false mid-turn — a reload, a session switch back
// into a working conversation, an error the loop recovered from — showed
// this dot solid while that one blinked.
export function renderCommDot() {
  const turn = turnInFlight();
  const tasks = tasksInFlight();
  // A question the model asked waits for you as a permission request
  // does, and the session panel draws both amber.
  const asking = !!session.pendingPermissionID || !!session.pendingAsk;
  commDotEl.classList.toggle('connected', session.connected);
  commDotEl.classList.toggle('active', session.connected && (turn || tasks));
  commDotEl.classList.toggle('asking', session.connected && asking);
  if (!session.connected) {
    commDotEl.title = 'not connected to the model (event stream is down)';
  } else if (asking) {
    commDotEl.title = session.pendingPermissionID
      ? 'waiting for you to answer a permission request'
      : 'waiting for you to answer a question';
  } else if (turn) {
    commDotEl.title = 'model is running your prompt';
  } else if (tasks) {
    // Blinking for a different reason, so it says a different thing. The
    // light means "work is happening here"; which work is the tooltip's
    // job, and a background task is the case where the prompt box is free
    // and something is still running.
    commDotEl.title = 'a background task is still running';
  } else {
    commDotEl.title = 'connected to the model, idle';
  }
}

export function setWaiting(v) {
  session.waiting = v;
  renderCommDot();
  if (!v) dequeueNext();
  renderStatusBar();
}

// setConnected records whether the event stream is up, and reports
// whether that is news. The caller needs the transition rather than the
// value: coming back up is the moment this client has to stop trusting
// what it remembers about a turn, and it is told that on every message,
// not only when something changed.
export function setConnected(v) {
  if (session.connected === v) return false;
  session.connected = v;
  renderCommDot();
  return true;
}

export function rememberPrompt(text) {
  // Sending ends any completion walk: the box is about to be empty, and
  // the next "/" starts a new one.
  resetCompletion();
  const h = session.history;
  if (h.length === 0 || h[h.length - 1] !== text) h.push(text);
  if (h.length > historyLimit) h.splice(0, h.length - historyLimit);
  session.historyIdx = h.length;
  session.historyDraft = '';
}

// recordHistoryEntry adds a prompt this client did not type: the ones the
// transcript replays when a session opens, and any sent from another client
// while it is open. That replay is what gives a reloaded — or reopened —
// session its recall list back, since nothing about history is persisted
// here.
//
// Unlike rememberPrompt it leaves navigation alone. An event arriving while
// someone is walking back through history must not yank the box out from
// under them, and appending at the end cannot move the entries they are
// already looking at.
//
// seq is the prompt event's. One no newer than the list has taken is a
// replay of what the list holds, and is not added again.
export function recordHistoryEntry(text, seq = 0) {
  if (!text) return;
  if (seq > 0) {
    if (seq <= historySeq(session.sessionID)) return;
    noteHistorySeq(session.sessionID, seq);
  }
  const h = session.history;
  if (h.length > 0 && h[h.length - 1] === text) return;
  const composing = session.historyIdx >= h.length;
  h.push(text);
  if (h.length > historyLimit) h.splice(0, h.length - historyLimit);
  if (composing) session.historyIdx = h.length;
}

// restartHistory empties the recall list for a replay of the whole
// conversation, which then fills it in order. A list taken from the tail
// noted the tail's newest prompt, and every earlier one the whole replay
// carried was skipped as already taken. Found by review.
export function restartHistory() {
  session.history.length = 0;
  session.historyIdx = 0;
  noteHistorySeq(session.sessionID, 0);
}

// navigatingHistory is true from the first Up until the walk ends (Down
// past the newest entry, or a new prompt sent). While it is true, Up and
// Down keep walking wherever the caret happens to be.
//
// Without it the second Up in a row did nothing: recall parks the caret at
// the end of the text it just inserted, and Up only recalled with the caret
// at offset 0 — so history was one entry deep unless you moved the caret
// back by hand between presses. The TUI never had this, because its
// condition is "the cursor is on the first visual row", which survives its
// own jump to the end.
export function navigatingHistory() {
  return session.historyIdx < session.history.length;
}

// endHistoryNavigation is called when the box is edited: at that point the
// recalled text has become a draft of its own, and the next Up should start
// a fresh walk from the newest entry rather than continuing one and
// throwing the edit away.
export function endHistoryNavigation() {
  session.historyIdx = session.history.length;
  session.historyDraft = '';
}

// Recall only fires when the caret is already at the very start (Up) or
// very end (Down) of the box, so arrows still move through a multi-line
// prompt normally and only reach for history at the boundary.
export function atInputStart() {
  return inputEl.selectionStart === 0 && inputEl.selectionEnd === 0;
}
export function atInputEnd() {
  const n = inputEl.value.length;
  return inputEl.selectionStart === n && inputEl.selectionEnd === n;
}

function setInputTo(text) {
  inputEl.value = text;
  autoResizeInput();
  const n = inputEl.value.length;
  inputEl.setSelectionRange(n, n);
}

export function historyPrev() {
  const h = session.history;
  if (h.length === 0 || session.historyIdx === 0) return false;
  if (session.historyIdx === h.length) session.historyDraft = inputEl.value;
  session.historyIdx--;
  setInputTo(h[session.historyIdx]);
  return true;
}

export function historyNext() {
  const h = session.history;
  if (session.historyIdx >= h.length) return false;
  session.historyIdx++;
  if (session.historyIdx === h.length) {
    setInputTo(session.historyDraft);
    session.historyDraft = '';
  } else {
    setInputTo(h[session.historyIdx]);
  }
  return true;
}

// cancelTurn stops the running turn. The "[cancelled]" transcript line
// comes from the turn.cancelled event the daemon broadcasts, so a cancel
// from any client is reported in every client the same way — but this
// client stops waiting on the strength of the reply, not the event.
// detachChild is stop's counterpart: the sub-agent this turn is waiting
// on keeps working, and the turn gets on with the rest of its job.
export async function detachChild() {
  if (!session.sessionID) return;
  try {
    const res = await apiClient.detachSessionChild(session.sessionID);
    if (res && res.detached) {
      // task_ids, since a debate's reviewers are let go of together.
      const ids = res.task_ids && res.task_ids.length ? res.task_ids : [res.task_id];
      appendTool(ids.length === 1
        ? `[system] let go of ${ids[0]}. It keeps working; its answer is in the task panel.`
        : `[system] let go of ${ids.join(' and ')}. They keep working; their answers are in the task panel.`);
    } else {
      appendTool('[system] nothing to let go of: this turn is not waiting on a sub-agent.');
    }
  } catch (err) {
    appendError(`could not let go of the sub-agent: ${err}`);
  }
}

export async function cancelTurn() {
  // turnInFlight, not session.waiting: the stop button is shown whenever
  // the daemon says this session is busy, so the key and the button that
  // share this function have to accept the same situations the button is
  // offered in — otherwise pressing stop on a turn this client did not
  // start is a no-op.
  if (!turnInFlight() || !session.sessionID) return;
  // Drop the queue here rather than waiting for the event, so a second Esc
  // press cannot race an already queued prompt out the door. Its lines
  // say so now: with nothing running there is no stop event to.
  session.promptQueue = [];
  abandonQueued();
  try {
    await apiClient.cancelSessionTurn(session.sessionID);
    // Either answer clears this client's spinner, for different reasons.
    //
    // "cancelled: false" means the daemon had nothing running, so the
    // spinner is stale and no event is coming to clear it. Without this,
    // Esc is a dead key in exactly the situation someone reaches for it.
    //
    // "cancelled: true" means the daemon did stop the turn, and a
    // turn.cancelled event follows for every attached client. But if this
    // client's event stream has quietly died — see the heartbeat in
    // sse.go for how that happens — the event never lands, and the
    // spinner stays up over a turn that is already over. Pressing stop
    // and watching nothing happen is the worst possible answer to a
    // request the daemon honoured, so this client acts on the reply it
    // holds in its hand. The event still does the job for everyone else.
    session.runningTool = '';
    setWaiting(false);
  } catch (err) {
    appendError(err);
  }
}

// dequeueNext sends the next queued prompt once the current turn has
// actually finished (setWaiting(false) was just called) — the common case
// for someone who kept typing while the model was still streaming a reply.
// No-op if nothing is queued.
export function dequeueNext(isRetry = false) {
  if (session.promptQueue.length === 0) return;
  const next = session.promptQueue.shift();
  const item = typeof next === 'string' ? { text: next, images: [] } : next;
  setWaiting(true);
  app.turnSends++;
  const parts = resendQueued(item.text);
  const sid = session.sessionID;
  apiClient.sendChatMessage(sid, item.text, item.images).then((reply) => {
    if (parts) noteReceipt(parts, reply);
  }, (err) => {
    if (apiClient.isBusy(err)) {
      // Refused after the page moved to another conversation: back in its
      // own box, not in the queue of the one shown.
      if (session.sessionID !== sid) {
        returnToDraft(sid, item.text);
        return;
      }
      // A stop came while this was on its way: it goes as the queue did.
      if (parts && !queueRefused(parts)) return;
      // Still busy — put it back and wait for the next turn.done.
      session.promptQueue.unshift(next);
      // Unless nothing is running, in which case that turn.done has
      // already fired and waiting for another is waiting forever. The
      // daemon returns this same 409 for "a turn ended between the two
      // checks, send it again", and the two are indistinguishable from
      // here, so the safe reading is the one that retries — once.
      if (!isRetry) retryQueueSoon();
      return;
    }
    // The line drawn when Enter was pressed stood for it while it was
    // queued; nothing took it, so it goes with the error, as it does
    // when the first send fails.
    // Its own line only. With none found, no line on screen stands for
    // it, and one with the same words stands for another send.
    if (parts) dropPendingUser(parts);
    setWaiting(false);
    appendError(err);
  });
}

// retryQueueSoon re-attempts the queue shortly after a 409.
//
// A 409 means one of two things and the reply does not say which: a turn
// really is running, in which case its turn.done will drain the queue and
// this retry finds nothing to do — or the turn ended in the gap between
// the daemon's two checks, in which case the turn.done has already fired
// and nothing else will ever come. Without this, the second case parked
// the message: the activity dot blinked forever, the status bar read
// "working... (1 queued)", and everything typed afterwards queued behind
// it.
// One retry, never a loop: if the second attempt is refused too, a turn
// really is running and its turn.done is what drains the queue.
let retryTimer = null;
function retryQueueSoon() {
  if (retryTimer) return;
  retryTimer = setTimeout(() => {
    retryTimer = null;
    if (session.promptQueue.length > 0) dequeueNext(true);
  }, 300);
}

// autoResizeInput grows the box to fit what is in it.
//
// It refuses to measure a box with no width, and that guard is the whole
// of a bug worth naming. scrollHeight in a zero-size layout is not a
// height, it is whatever the engine had lying around; writing it as an
// inline height makes it permanent, because nothing measures again once
// the window has a size. Measured on a page loaded into a window that
// was not on screen yet: the composer came up at height 996px, which
// max-height then drew as a 240px box over a third of the window, empty.
//
// Hence also the resize listener in main.js. A window that gains a size
// is the one moment a stale height can be corrected, and until now no
// code ran there.
//
// The row the box sits in keeps its height while the box is collapsed to
// be measured. Without that, the collapse moved the transcript above it,
// and reading scrollHeight laid out the whole conversation on screen,
// once a keystroke. The live transcript is never cut back to the tail an
// opened conversation starts with, so that cost grew for as long as the
// window stayed open. Measured in Chrome with 38,000 elements on screen:
// 3 to 4 ms a keystroke, and 0.05 to 0.07 ms with the row held, at
// display scales 1, 1.25 and 1.5.
//
// The computed height, not offsetHeight: offsetHeight is rounded to a
// whole pixel, and at a display scale of 1.25 or 1.5 the row is not a
// whole number of pixels high. Held at the rounded height, the row still
// moved, and the cost was the same as not holding it.
//
// Most keys do not collapse the box at all. The box is set to its own
// scrollHeight, and read as it stands, its scrollHeight is that height
// again while what is in it has not changed height, and more once what is
// in it reaches past it: the same number the collapse gives. Only less
// says the contents may fit a smaller box, a line taken out, and only
// then is the box collapsed to measure them. Less than the height set,
// not than clientHeight: in WebKit at a page zoom of 1.1, a box 59 high
// with one line in it reports a clientHeight of 57 and a scrollHeight of
// 58, which reads as contents past the box and kept it from shrinking.
//
// The shrink is seen only because of the box's border. The box is
// border-box with a 1 px border (style.css #input), so the room inside
// it is 2 px less than the height set, and a box holding a line less
// reports that room as its scrollHeight: less than the height set.
// Without the border, scrollHeight would never read below the height
// set, and the box would never shrink.
//
// WebKit, which draws the desktop app on macOS, lays out the whole page
// at every read that needs a layout, the row held or not: each read
// after the first cost as much as the key itself. Measured in WKWebView
// with 38,000 elements in a transcript of ordinary turns: 1.15 ms a key
// collapsing the box, 1.73 ms collapsing it with the row held, and
// 0.55 ms reading it as it stands, the same as the key with no
// measurement at all (0.65 ms). Chrome: 0.02 ms.
export function autoResizeInput() {
  if (!inputEl.offsetWidth) return;
  const need = inputEl.scrollHeight;
  const shown = parseFloat(inputEl.style.height);
  if (need > shown) {
    inputEl.style.height = need + 'px';
    return;
  }
  if (need === shown) return;
  const row = inputEl.parentNode;
  const held = row && row.style && typeof getComputedStyle === 'function' ? getComputedStyle(row).height : '';
  const was = held ? row.style.height : '';
  if (held) row.style.height = held;
  inputEl.style.height = 'auto';
  inputEl.style.height = inputEl.scrollHeight + 'px';
  if (held) row.style.height = was;
}

export function insertAtCursor(el, text) {
  const start = el.selectionStart ?? el.value.length;
  const end = el.selectionEnd ?? el.value.length;
  el.value = el.value.slice(0, start) + text + el.value.slice(end);
  const pos = start + text.length;
  el.selectionStart = el.selectionEnd = pos;
  el.focus();
}

const SUPPORTED_IMAGE_TYPES = new Set([
  'image/png',
  'image/jpeg',
  'image/gif',
  'image/webp',
]);
const MAX_IMAGE_BYTES = 10 * 1024 * 1024; // 10MB

// The most one image may be on every wire the daemon sends to: Bedrock's
// 3.75 MB, and 8000 pixels a side. The daemon refuses past these
// (provider.ImageTooBig), and an image a server refused stayed in the
// conversation and failed every request after it.
const MAX_ONE_IMAGE_BYTES = 3750000;
const MAX_IMAGE_SIDE = 8000;
// The long side an image past those limits is scaled down to: the most
// the newest Claude models read at full resolution. A larger image is
// scaled down by the model's server anyway, so nothing is lost there.
const SHRINK_SIDE = 2576;

// fitWithin is w x h scaled down, keeping its shape, so neither side is
// over maxSide. An image already within it is returned as it is.
export function fitWithin(w, h, maxSide) {
  if (w <= maxSide && h <= maxSide) return { w, h };
  const scale = maxSide / Math.max(w, h);
  return { w: Math.max(1, Math.round(w * scale)), h: Math.max(1, Math.round(h * scale)) };
}

// newCanvas is a canvas of w x h with a way to encode it, in whichever
// form this page has: OffscreenCanvas where there is one, a document
// canvas otherwise.
function newCanvas(w, h) {
  if (typeof OffscreenCanvas === 'function') {
    const c = new OffscreenCanvas(w, h);
    return { ctx: c.getContext('2d'), encode: (type, quality) => c.convertToBlob({ type, quality }) };
  }
  if (typeof document !== 'undefined' && typeof document.createElement === 'function') {
    const c = document.createElement('canvas');
    if (typeof c.getContext !== 'function' || typeof c.toBlob !== 'function') return null;
    c.width = w;
    c.height = h;
    return { ctx: c.getContext('2d'), encode: (type, quality) => new Promise((r) => c.toBlob(r, type, quality)) };
  }
  return null;
}

// fitImage is file as it can be sent: the file itself when it is within
// the limits, a smaller copy when it is not, or an error saying why there
// is none. A copy is PNG when that fits, and JPEG when only that does.
//
// A page that cannot read an image's size (no createImageBitmap) judges
// it on its bytes alone, and the daemon checks the pixels.
async function fitImage(file, mediaType) {
  const size = file.size || 0;
  let bitmap = null;
  if (typeof createImageBitmap === 'function') {
    try {
      bitmap = await createImageBitmap(file);
    } catch (_) {
      bitmap = null;
    }
  }
  const tooWide = bitmap && (bitmap.width > MAX_IMAGE_SIDE || bitmap.height > MAX_IMAGE_SIDE);
  if (size <= MAX_ONE_IMAGE_BYTES && !tooWide) {
    if (bitmap && typeof bitmap.close === 'function') bitmap.close();
    return { file, mediaType };
  }
  const what = tooWide ? `${bitmap.width}x${bitmap.height} pixels` : `${size} bytes`;
  const limit = `the limits are ${MAX_ONE_IMAGE_BYTES} bytes and ${MAX_IMAGE_SIDE} pixels a side`;
  const cannot = { error: `image not attached: it is ${what} (${limit}), and this page cannot make a smaller copy` };
  if (!bitmap) return cannot;
  const { w, h } = fitWithin(bitmap.width, bitmap.height, SHRINK_SIDE);
  // The decoded bitmap is released however this ends: a 9000x4000 one is
  // over 100 MB, and the likeliest failure here is running out of room.
  let canvas;
  try {
    canvas = newCanvas(w, h);
    if (!canvas || !canvas.ctx) return cannot;
    canvas.ctx.drawImage(bitmap, 0, 0, w, h);
  } finally {
    if (typeof bitmap.close === 'function') bitmap.close();
  }
  // Each encoding on its own: a page that cannot write one (PNG at this
  // size, or a type it lacks) may still write the next.
  let lastError = null;
  let encoded = false;
  for (const [type, quality] of [['image/png', undefined], ['image/jpeg', 0.9], ['image/jpeg', 0.75]]) {
    let blob = null;
    try {
      blob = await canvas.encode(type, quality);
    } catch (err) {
      lastError = err;
      continue;
    }
    encoded = encoded || !!blob;
    if (blob && blob.size <= MAX_ONE_IMAGE_BYTES) return { file: blob, mediaType: type, scaled: { w, h } };
  }
  // Nothing written at all is a failure to report as one; a copy written
  // and too big is the message below.
  if (!encoded && lastError) throw lastError;
  return { error: `image not attached: it is ${what} (${limit}), and a ${w}x${h} copy is still too big` };
}

const B64_CHARS = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/';
function bytesToBase64(bytes) {
  let result = '';
  const len = bytes.length;
  for (let i = 0; i < len; i += 3) {
    const b0 = bytes[i];
    const b1 = i + 1 < len ? bytes[i + 1] : 0;
    const b2 = i + 2 < len ? bytes[i + 2] : 0;
    result += B64_CHARS[b0 >> 2];
    result += B64_CHARS[((b0 & 3) << 4) | (b1 >> 4)];
    result += i + 1 < len ? B64_CHARS[((b1 & 15) << 2) | (b2 >> 6)] : '=';
    result += i + 2 < len ? B64_CHARS[b2 & 63] : '=';
  }
  return result;
}

async function readFileBase64(file) {
  if (typeof file.base64 === 'string') return file.base64;
  if (typeof file.data === 'string') return file.data;
  if (typeof file.arrayBuffer === 'function') {
    const buf = await file.arrayBuffer();
    return bytesToBase64(new Uint8Array(buf));
  }
  if (typeof FileReader !== 'undefined') {
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => {
        const res = reader.result || '';
        const comma = res.indexOf(',');
        resolve(comma >= 0 ? res.slice(comma + 1) : res);
      };
      reader.onerror = reject;
      reader.readAsDataURL(file);
    });
  }
  throw new Error('cannot read file data');
}

let attachedImages = [];
let attachmentsEl = null;

export function getAttachedImages() {
  return [...attachedImages];
}

export function clearAttachedImages() {
  attachedImages = [];
  renderAttachments();
}

export function removeAttachedImage(index) {
  if (index >= 0 && index < attachedImages.length) {
    attachedImages.splice(index, 1);
    renderAttachments();
  }
}

export function getAttachmentsEl() {
  return attachmentsEl;
}

function getOrCreateAttachmentsEl() {
  if (attachmentsEl) return attachmentsEl;
  attachmentsEl = document.createElement('div');
  attachmentsEl.className = 'composer-attachments';
  attachmentsEl.style.display = 'none';
  const footer = inputEl ? inputEl.parentNode : null;
  if (footer && footer.parentNode) {
    footer.parentNode.insertBefore(attachmentsEl, footer);
  } else if (centerEl) {
    centerEl.appendChild(attachmentsEl);
  }
  return attachmentsEl;
}

function renderAttachments() {
  const container = getOrCreateAttachmentsEl();
  while (container.firstChild) {
    container.removeChild(container.firstChild);
  }
  if (attachedImages.length === 0) {
    container.style.display = 'none';
    return;
  }
  container.style.display = 'flex';
  attachedImages.forEach((img, idx) => {
    const item = document.createElement('div');
    item.className = 'attachment-item';

    const thumb = document.createElement('img');
    thumb.className = 'attachment-thumb';
    thumb.src = `data:${img.mediaType};base64,${img.data}`;
    thumb.alt = img.name || 'attached image';
    item.appendChild(thumb);

    const removeBtn = document.createElement('button');
    removeBtn.className = 'attachment-remove';
    removeBtn.type = 'button';
    removeBtn.textContent = '×';
    removeBtn.title = 'Remove attachment';
    removeBtn.addEventListener('click', (e) => {
      e.preventDefault();
      e.stopPropagation();
      removeAttachedImage(idx);
    });
    item.appendChild(removeBtn);

    container.appendChild(item);
  });
}

export async function handlePaste(e) {
  const clipboardData = e.clipboardData;
  if (!clipboardData || !clipboardData.items) return;
  const items = clipboardData.items;

  let imageItem = null;
  for (let i = 0; i < items.length; i++) {
    const it = items[i];
    const t = (it.type || '').toLowerCase().trim();
    if (t.startsWith('image/') || (it.kind === 'file' && t.startsWith('image/'))) {
      imageItem = it;
      break;
    }
  }
  if (!imageItem) return;

  e.preventDefault();

  const file = typeof imageItem.getAsFile === 'function' ? imageItem.getAsFile() : (imageItem.file || imageItem);
  if (!file) return;
  await addImageFile(file, 'pasted-image');
}

// addImageFile puts one image file on the composer, through the same path
// pasted images take: type check, size check, base64 read, thumbnail row.
// Dropped files arrive here from main.js; pasted ones from handlePaste
// above. One path so a PNG behaves the same however it reached the box.
export async function addImageFile(file, fallbackName) {
  let rawType = ((file.type || '') + '').toLowerCase().trim();
  if (rawType === 'image/jpg') rawType = 'image/jpeg';

  if (!SUPPORTED_IMAGE_TYPES.has(rawType)) {
    appendError(`unsupported image type "${file.type}": only PNG, JPEG, GIF, and WEBP are supported`);
    return false;
  }

  let fitted;
  try {
    fitted = await fitImage(file, rawType);
  } catch (err) {
    appendError(`could not read image: ${err}`);
    return false;
  }
  if (fitted.error) {
    appendError(fitted.error);
    return false;
  }

  const fileSize = fitted.file.size || 0;
  const overTotal = () => fileSize + attachedImages.reduce((sum, img) => sum + (img.size || 0), 0) > MAX_IMAGE_BYTES;
  if (overTotal()) {
    appendError(`image exceeds the 10MB limit (${fileSize} bytes)`);
    return false;
  }

  try {
    const b64 = await readFileBase64(fitted.file);
    // Asked again after the read: two images pasted together each passed
    // the check above before either was added, and together went over.
    if (overTotal()) {
      appendError(`image exceeds the 10MB limit (${fileSize} bytes)`);
      return false;
    }
    attachedImages.push({
      mediaType: fitted.mediaType,
      data: b64,
      size: fileSize || (b64 ? Math.floor(b64.length * 0.75) : 0),
      name: file.name || fallbackName || 'image',
    });
    renderAttachments();
    return true;
  } catch (err) {
    appendError(`could not read image: ${err}`);
    return false;
  }
}

inputEl.addEventListener('paste', handlePaste);

// askNobodyWaiting is told no daemon is waiting on the model question
// id: a stale resolution or a stale copy of it, or its turn declared lost.
// The box lets go of it. An answer from here still on its way leaves the
// rest to that answer's outcome, since it may have got through.
// Otherwise the question's line, if it still invites a reply, says it was
// left unanswered: whether the box holds it, a newer question took the
// box, or an answer to it was refused or failed behind a newer question.
export function askNobodyWaiting(id) {
  if (session.pendingAsk === id) session.pendingAsk = null;
  const answering = session.answeringAsks.get(id);
  if (answering && answering.inFlight) {
    answering.stale = true;
    return;
  }
  session.answeringAsks.delete(id);
  leaveAskUnanswered(id);
}

// openWait is the timer of a send waiting for the page to open a
// conversation, or null.
let openWait = null;

// Enter before the page has opened a conversation. It opens one as it
// starts (the last one shown, or a new one), and a prompt typed in the
// moment before that went to /api/sessions/null/messages: refused, and the
// text gone from the box with it. The text now stays in the box and goes
// once a conversation is open. Given up after OPEN_WAIT_MS, text still in
// the box: a page that opens nothing in that time has said why already.
const OPEN_WAIT_MS = 30000;
function sendOnceOpen() {
  if (openWait) return;
  const started = Date.now();
  const tick = () => {
    openWait = null;
    if (session.sessionID) {
      sendMessage();
      return;
    }
    if (Date.now() - started < OPEN_WAIT_MS) openWait = setTimeout(tick, 100);
  };
  openWait = setTimeout(tick, 100);
}

export async function sendMessage() {
  const text = inputEl.value.trim();
  const images = attachedImages.map((img) => ({
    media_type: img.mediaType,
    data: img.data,
  }));
  if (!text && images.length === 0) return;
  if (!session.sessionID) {
    sendOnceOpen();
    return;
  }

  // The window picker opens whatever the conversation is doing. It
  // sends the daemon nothing, and the model may be waiting, mid-turn or
  // on a question, for exactly this window to be connected: taken as
  // the answer, or refused as a command a running turn cannot take, the
  // person would have no way to connect one from the keyboard.
  if (images.length === 0 && appsPickerFilter(text) !== null) {
    rememberPrompt(text);
    inputEl.value = '';
    autoResizeInput();
    await tryLocalCommand(text);
    return;
  }

  // A question the model asked mid-turn takes the box's next message as
  // its answer, in the person's own words. That is the escape hatch that
  // keeps four canned options from being a dead end: the right answer is
  // often "neither, do X", and a dialog that could not carry it would
  // force cancelling the turn to say so.
  //
  // An answer that fails puts the question back while the daemon may
  // still be waiting on it, as a permission request is put back: the box
  // is armed again under the line that invites the reply. Not once the
  // daemon has said nobody is waiting (askNobodyWaiting), which says so on
  // the line instead, and not when the question was resolved meanwhile. A
  // 404 says the daemon is not waiting now, which an answer from another
  // window also produces: what became of the question is left to its
  // resolution.
  //
  // An answer is text. An image alone answers nothing: it goes on to the
  // paths below, which keep it attached and say why it was not sent. It
  // was sent as an empty answer, and the image went nowhere. Found by
  // review.
  if (session.pendingAsk && text) {
    const id = session.pendingAsk;
    session.pendingAsk = null;
    // Looked up again when the answer comes back: a switch to another
    // conversation in the meantime starts its own record, and nothing of
    // this answer's belongs in it.
    const answering = { inFlight: true, stale: false };
    session.answeringAsks.set(id, answering);
    inputEl.value = '';
    autoResizeInput();
    try {
      await apiClient.answerQuestion(session.sessionID, id, text);
      // The daemon took the answer, so it is not waiting on the question
      // any more, whatever else was sent for it: a second answer, typed
      // after loading the whole conversation armed the box for it again,
      // is not put back when it fails, and the box is not left armed.
      // Nor is its line to say otherwise later: a stale resolution can
      // overtake the real one.
      session.answeringAsks.delete(id);
      forgetAskLine(id);
      if (session.pendingAsk === id) {
        session.pendingAsk = null;
        renderCommDot();
      }
    } catch (err) {
      appendTool(`[could not answer: ${err}]`);
      if (session.answeringAsks.get(id) === answering) {
        answering.inFlight = false;
        if (answering.stale) {
          session.answeringAsks.delete(id);
          leaveAskUnanswered(id);
        } else if (!apiClient.isNotPending(err)) {
          session.answeringAsks.delete(id);
          if (!session.pendingAsk) {
            session.pendingAsk = id;
            renderCommDot();
          }
        }
      }
    }
    return;
  }

  // A turn is already running: send the prompt anyway. The daemon hands
  // it to the running turn, which picks it up at its next tool call — so
  // "actually, skip the tests" reaches the model while it is still
  // working, instead of waiting for it to finish the wrong thing first.
  //
  // Commands still wait for the turn to end — they don't go through the
  // /messages endpoint, so there is nothing to hand over.
  if (turnInFlight()) {
    if (images.length > 0) {
      appendTool("Images cannot be sent while a turn is in progress — wait for it to finish, or press Esc to cancel it.");
      return;
    }
    if (isPlainPrompt(text)) {
      rememberPrompt(text);
      inputEl.value = '';
      autoResizeInput();
      // The real transcript line comes from the message.user event the
      // daemon writes when the model is actually given the text. Until
      // then this stands in for it, since the wait can be minutes; it is
      // removed when that event lands.
      const parts = appendPendingUser(text, true);
      app.turnSends++;
      const sid = session.sessionID;
      apiClient.sendChatMessage(sid, text).then((reply) => noteReceipt(parts, reply), (err) => {
        if (apiClient.isBusy(err)) {
          // Refused after the page moved to another conversation: back in
          // its own box, not in the queue of the one shown.
          if (session.sessionID !== sid) {
            returnToDraft(sid, text);
            return;
          }
          // The turn ended in the gap. Queue it for dequeueNext, which
          // fires on the turn.done that is already on its way. Unless that
          // end was a stop, which came first: it goes as the queue did.
          if (queueRefused(parts)) session.promptQueue.push(text);
          renderStatusBar();
          return;
        }
        // Nothing took it, so the placeholder is a lie: remove it with the
        // error, rather than leaving "sent" above the reason it wasn't.
        dropPendingUser(parts);
        appendError(err);
      });
    } else {
      // A command cannot be handed to the running turn: the daemon passes
      // mid-turn text straight to the model, so "/compact" would arrive as
      // four words of chat rather than running. Queueing it is not safe
      // either — if a second turn has started by the time the queue
      // drains, it takes the same path and reaches the model as text.
      //
      // So it is refused, and said out loud. Before this the Enter did
      // nothing whatsoever: no request, nothing queued, no message, the
      // text still sitting in the box. The TUI has always explained this;
      // this is the same sentence.
      appendTool(`${text} can't run while a turn is in progress — wait for it to finish, or press Esc to cancel it.`);
    }
    return;
  }

  if (text) rememberPrompt(text);
  inputEl.value = '';
  autoResizeInput();
  clearAttachedImages();

  if (text && (await tryLocalCommand(text))) return;

  // A dimmed stand-in for the user line, drawn now and replaced by the real
  // one when the daemon's message.user event lands. The authoritative line
  // still comes from that event, so a replayed session shows exactly what a
  // live one did — but the gap before it arrives is the whole time the
  // daemon spends starting a turn (hooks, delegation, the first request),
  // and an Enter that leaves the screen unchanged for seconds reads as an
  // Enter that did not register.
  // As the daemon reads it (matchToggleCommand): the name alone, or a
  // space and an argument. Found by review.
  session.rewindAsked = /^\/rewind( |$)/i.test(text);
  const parts = appendPendingUser(text, false, images);
  setWaiting(true);
  const sid = session.sessionID;
  try {
    app.turnSends++;
    noteReceipt(parts, await apiClient.sendChatMessage(sid, text, images));
  } catch (err) {
    if (apiClient.isBusy(err)) {
      // Refused after the page moved to another conversation: back in its
      // own box, not in the queue of the one shown.
      if (session.sessionID !== sid) {
        returnToDraft(sid, text);
        return;
      }
      // The daemon already has a turn running (a race window, or a turn
      // another client started). Queue material, not an error: the running
      // turn's turn.done will drain it. waiting stays true so further
      // prompts queue too.
      // Unless a stop came first: it goes as the queue did.
      if (!queueRefused(parts)) return;
      session.promptQueue.unshift(images.length > 0 ? { text, images } : text);
      renderStatusBar();
      retryQueueSoon();
      return;
    }
    dropPendingUser(parts);
    setWaiting(false);
    appendError(err);
  }
}
