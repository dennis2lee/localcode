// The settings the page keeps for itself: the one place that reads and
// writes them.
//
// They live in localStorage, which belongs to the person and their screen
// rather than to the daemon. In a browser tab that is all there is to it.
// In the desktop window the storage is tied to an address the window does
// not always get back (see js/kept.js), so there each change is also sent
// to the daemon, which writes it into ~/.localcode/window-state.json
// before it answers. js/kept.js reads that file back at the start of the
// next page. Nothing here waits for the daemon: the page draws its own
// copy, and the sending goes on behind it.
//
// Every read and write is wrapped: a private window, cleared site data or
// a storage quota all throw, and none of them is a reason for the page
// not to draw.

// The page's own names. The daemon refuses any other.
const OWN = /^(?:localcode\.[A-Za-z0-9][A-Za-z0-9._-]{0,63}|archiveOpen)$/;

// A request small enough to be finished by the browser after the page is
// gone, which is what a change made just before the window closes needs.
// The browser's limit is 64 KiB of body, counted in bytes, and it refuses
// a larger one outright rather than sending it without the promise. One
// unit of a JavaScript string is at most three bytes when it is sent,
// which is the bound used: counting units alone let a body of Korean
// group names through at a third of its real size, and every retry was
// refused.
const KEEPALIVE_MAX = 60000;
const BYTES_PER_CHAR = 3;

// How many times a write that failed is sent before it is left for the
// next change: six, with the waits doubling from 0.3 s, is 9.3 s in all.
const RETRIES = 6;

import { applyItemOps } from './itemops.js';

// keeping is whether this page writes to the daemon: js/kept.js got an
// answer at the start of this page, which it only asks for in the desktop
// window.
function keeping() {
  if (typeof window === 'undefined') return false;
  return window.localcodeKept === 'read' || window.localcodeKept === 'nothing yet';
}

export function readPref(key) {
  // What the storage would not take, in the desktop window: see unstored.
  if (unstored.has(key)) return unstored.get(key);
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

// What this page holds under a name that its storage would not take, in
// the desktop window. Empty while storage takes writes, which is all but
// always, and then nothing here is done differently for it.
//
// Storage that refuses a write goes on answering with the value from
// before it. A page that went by that answer built its next change of a
// value on one that left out its last, sent nothing for a change back to
// the value the storage still gave, and took a fold another window made
// for one it already had. The file is where the window's settings are
// kept, so the page goes on from what it read from the file or sent to
// it, and the storage only costs this address its own copy. A browser
// tab sends nothing and has only its storage to go by, as before.
const unstored = new Map();

// writePref keeps value under key, or forgets key when value is empty.
export function writePref(key, value) {
  const v = value === null || value === undefined || value === '' ? null : String(value);
  const held = unstored.has(key);
  let was = held ? unstored.get(key) : undefined;
  try {
    if (!held) was = localStorage.getItem(key);
    if (v === null) localStorage.removeItem(key);
    else localStorage.setItem(key, v);
    unstored.delete(key);
  } catch {
    // Storage refused: this page keeps the choice, and the next page at
    // this address starts without it unless the window's file has it.
    if (keeping() && OWN.test(key)) unstored.set(key, v);
  }
  // Nothing changed, so there is nothing to send: several of these are
  // written again on every page load with the value they already have.
  if (was === v) return;
  keep(key, [{ op: 'set', value: v }]);
}

// setCopy makes value this page's copy of key, without sending it: it is
// a change already on its way, or the file's own value.
function setCopy(key, value) {
  try {
    if (value === null) localStorage.removeItem(key);
    else localStorage.setItem(key, value);
    unstored.delete(key);
  } catch {
    if (keeping() && OWN.test(key)) unstored.set(key, value);
  }
}

// changePref makes ops (js/itemops.js) to the value under key: one that
// holds several items, the panel widths, the panels each conversation
// shows, the folded groups.
//
// Two browser tabs share one localStorage, and a tab starts from what the
// other last wrote. Two desktop windows do not: each is on its own port,
// with its own storage, filled from the file when its page started (see
// js/kept.js). A whole value written after one item of that copy changed
// put every other item back to what the page had read then: hiding a
// panel for one conversation in one window brought back the panel
// another window had hidden for a different conversation since.
//
// So in the window the change goes to the daemon as it is, and the daemon
// makes it to the value the file has. The page makes it to its own copy
// at once, and draws that. The answer brings the file's value, which may
// hold what another window has changed since: it becomes this page's
// copy, with the changes made here since the request was sent made to it
// again, and what watches the name is told (watchPref).
//
// A change is sent even when it changes nothing here. The file can hold
// more than this page's copy, and the answer is how the page learns of it:
// opening a conversation is one, so the panels another window chose for it
// are the ones it shows.
export function changePref(key, ops) {
  const before = readPref(key);
  const after = applyItemOps(before, ops);
  if (after !== before) setCopy(key, after);
  keep(key, ops);
}

// What watches a name for the file's value arriving, by name.
const watchers = new Map();

// watchPref has fn(before, after) called when the file's value of key
// arrives and is not this page's copy: another window changed an item of
// it. after is this page's copy from then on.
export function watchPref(key, fn) {
  if (!watchers.has(key)) watchers.set(key, []);
  watchers.get(key).push(fn);
}

// What has not reached the daemon yet, by name: the changes to make, in
// order. A value written whole is one change that replaces everything
// before it.
const waiting = new Map();
let sending = false;
// Whether a send is due once the code that made a change has finished.
let due = false;
// Whether a change was made while a request was on its way.
let arrived = false;

// joined is the changes in a, then those in b, from the last value written
// whole on.
function joined(a, b) {
  const all = [...a, ...b];
  for (let i = all.length - 1; i > 0; i--) {
    if (all[i].op === 'set') return all.slice(i);
  }
  return all;
}

function keep(key, ops) {
  if (!keeping() || !OWN.test(key)) return;
  waiting.set(key, joined(waiting.get(key) || [], ops));
  arrived = true;
  // Sent when the code that made the change has finished, so every change
  // one click makes goes in one request. Sent at once, the first change
  // went alone and the others waited for its answer, which a window
  // closed straight after the click never gets: they were not sent.
  if (due) return;
  due = true;
  queueMicrotask(() => {
    due = false;
    send();
  });
}

// onWire is how a name's changes are sent: a value written whole as the
// value, anything else as the changes.
function onWire(ops) {
  return ops.length === 1 && ops[0].op === 'set' ? ops[0].value : { ops };
}

// took reads the daemon's answer to changes: the value each name has in
// the file now. The changes made here since it was sent are made to it
// again, so the page's copy is the file's with them, as the file will be
// once they arrive.
async function took(res, batch) {
  let answer;
  try {
    answer = await res.json();
  } catch {
    return;
  }
  const kept = answer && answer.kept;
  if (!kept || typeof kept !== 'object' || Array.isArray(kept)) return;
  for (const [key, ops] of batch) {
    // A value written whole is not answered: the page has it already.
    const wire = onWire(ops);
    if (wire === null || typeof wire !== 'object') continue;
    if (!Object.prototype.hasOwnProperty.call(kept, key)) continue;
    const theirs = kept[key];
    // The daemon writes strings. Anything else is not read as a value,
    // which is the rule js/kept.js has.
    if (theirs !== null && typeof theirs !== 'string') continue;
    const after = applyItemOps(theirs, waiting.get(key) || []);
    const before = readPref(key);
    if (after === before) continue;
    setCopy(key, after);
    for (const fn of watchers.get(key) || []) {
      try {
        fn(before, after);
      } catch (err) {
        console.error(`drawing ${key} as the file has it:`, err);
      }
    }
  }
}

// send writes what is waiting, one request at a time. A request that
// fails is tried again, a little later each time, for about ten seconds:
// long enough for a daemon that is being replaced under the window. Then
// it stops, and what was not taken goes with the next change. A request
// the daemon refuses is dropped, because sending it again changes nothing.
async function send() {
  if (sending) return;
  sending = true;
  try {
    let failed = 0;
    // Whether a request may ask to outlive the page. Given up for the
    // rest of this run once a request that asked was not sent at all:
    // the limit is shared with every other such request of the page.
    let outlive = true;
    while (waiting.size > 0) {
      arrived = false;
      const batch = new Map(waiting);
      waiting.clear();
      const body = JSON.stringify(Object.fromEntries([...batch].map(([k, ops]) => [k, onWire(ops)])));
      const keepalive = outlive && body.length * BYTES_PER_CHAR <= KEEPALIVE_MAX;
      let done = false;
      let refusedUnsent = false;
      let res = null;
      try {
        res = await fetch('/api/window/state', {
          method: 'PUT',
          headers: { 'Content-Type': 'application/json' },
          body,
          keepalive,
        });
        done = res.ok || (res.status >= 400 && res.status < 500);
      } catch {
        // The daemon is not answering, or the browser would not send
        // it as one that outlives the page.
        if (keepalive) {
          outlive = false;
          refusedUnsent = true;
        }
      }
      if (done) {
        failed = 0;
        if (res.status === 200) await took(res, batch);
        continue;
      }
      // Sent again, before what was changed meanwhile.
      for (const [k, ops] of batch) waiting.set(k, joined(ops, waiting.get(k) || []));
      // Sent plainly at once, and not counted: it may never have left.
      if (refusedUnsent) continue;
      failed += 1;
      if (failed >= RETRIES) {
        // Stopped here, unless something was changed while this last
        // request was on its way: that change has not been tried once,
        // and the daemon may be answering again.
        if (!arrived) return;
        failed = 0;
      }
      await new Promise((resolve) => setTimeout(resolve, Math.min(5000, 300 * 2 ** Math.max(0, failed - 1))));
    }
  } finally {
    sending = false;
  }
}

// handOver gives the daemon what this address already holds, the first
// time a page finds that nothing has been kept: the settings somebody made
// before this file existed are the ones to keep, not ones to lose.
function handOver() {
  if (!keeping() || window.localcodeKept !== 'nothing yet') return;
  window.localcodeKept = 'read';
  try {
    for (let i = 0; i < localStorage.length; i++) {
      const key = localStorage.key(i);
      if (typeof key !== 'string' || !OWN.test(key)) continue;
      const value = localStorage.getItem(key);
      // As a value the file does not have yet: another window that found
      // nothing either may have begun the file since, and what it wrote
      // is not replaced.
      if (value !== null && value !== '') waiting.set(key, [{ op: 'init', value }]);
    }
  } catch { /* storage refused: nothing to hand over */ }
  if (waiting.size > 0) send();
}

handOver();
