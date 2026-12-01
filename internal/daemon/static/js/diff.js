// A line diff for edit and write_file tool cards.
//
// An edit or a write_file result says a file changed but not what
// changed in it ("replaced 1 occurrence in main.go"), and the full
// arguments and result sit one click away inside a <pre> nobody opens
// for a one-line change. This module builds the before/after view from
// what the tool.end event carries: edit's input holds both old_string
// and new_string, a created file's input holds its content, and since
// v0.184.0 a replaced file's old text rides beside the result as
// "before" (see Result.Before in internal/tools). That one is diffed
// line by line (diffFileLines), since the whole file is not the change.
//
// No HTML is produced here, only {kind, text} rows. transcript.js turns
// each row into a textContent node, so a diff of hostile file content
// cannot become an element — the same rule transcript.js states for
// everything it appends.

// diffMaxInputLines bounds the inputs before any work happens. edit's
// old_string is usually a handful of lines, but replace_all on a big
// block or a whole created file can be thousands; the trim below is
// linear, but rendering thousands of rows would still bury the
// conversation the card is collapsing for. Past the bound there is no
// diff rather than a slow one.
export const diffMaxInputLines = 400;

// diffMaxRenderLines bounds what transcript.js draws of one diff. The
// card starts collapsed, so a fifty-line diff costs nothing on screen —
// but opening it should still not mean scrolling through a whole file.
export const diffMaxRenderLines = 100;

// diffLines reduces two texts to removed/added rows with their shared
// head and tail kept as context. Only the common prefix and suffix are
// trimmed and the middle is one removed block followed by one added
// block, rather than a full LCS: an edit's old_string/new_string are
// the changed region itself, so the middle IS the change, and the
// linear scan stays honest on inputs where a quadratic diff would not.
export function diffLines(oldText, newText) {
  const oldL = String(oldText ?? '').split('\n');
  const newL = String(newText ?? '').split('\n');
  if (oldL.length > diffMaxInputLines || newL.length > diffMaxInputLines) return null;
  let head = 0;
  while (head < oldL.length && head < newL.length && oldL[head] === newL[head]) head++;
  let tail = 0;
  while (tail < oldL.length - head && tail < newL.length - head &&
    oldL[oldL.length - 1 - tail] === newL[newL.length - 1 - tail]) tail++;
  const out = [];
  // One shared line on each side locates the change; the rest of the
  // shared head/tail is the file around it, which the result text
  // already quotes back ("The file now reads:").
  const ctxHead = oldL.slice(Math.max(0, head - 1), head);
  for (const t of ctxHead) out.push({ kind: 'ctx', text: t });
  for (const t of oldL.slice(head, oldL.length - tail)) out.push({ kind: 'del', text: t });
  for (const t of newL.slice(head, newL.length - tail)) out.push({ kind: 'add', text: t });
  const tailCtx = oldL.slice(oldL.length - tail, oldL.length - tail + (tail > 0 ? 1 : 0));
  for (const t of tailCtx) out.push({ kind: 'ctx', text: t });
  // All shared: the tool reported an edit that changed nothing (edit.go
  // says so outright when new_string is identical). No rows, no card.
  if (!out.some((r) => r.kind === 'del' || r.kind === 'add')) return [];
  return out;
}

// diffFileLines is a line diff of two whole files, for a write_file that
// replaced one. diffLines' one block is right for an edit, whose texts
// are the changed region; for a file rewritten with two lines changed a
// hundred lines apart it would mark all hundred removed and added. This
// matches lines by their longest common subsequence instead, which is
// quadratic, and is bounded by diffMaxInputLines a side as diffLines is:
// 400 by 400 is 160,000 cells. Each change keeps one shared line of
// context on each side, as diffLines does, and a run of shared lines
// between two changes is one 'gap' row saying how many there are.
export function diffFileLines(oldText, newText) {
  const a = fileLines(oldText);
  const b = fileLines(newText);
  if (a.length > diffMaxInputLines || b.length > diffMaxInputLines) return null;
  const w = b.length + 1;
  // lcs[i*w+j] is the length of the longest common subsequence of
  // a[i:] and b[j:].
  const lcs = new Uint16Array((a.length + 1) * w);
  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--) {
      lcs[i * w + j] = a[i] === b[j]
        ? lcs[(i + 1) * w + j + 1] + 1
        : Math.max(lcs[(i + 1) * w + j], lcs[i * w + j + 1]);
    }
  }
  const ops = [];
  let i = 0;
  let j = 0;
  while (i < a.length || j < b.length) {
    if (i < a.length && j < b.length && a[i] === b[j]) {
      ops.push({ kind: 'ctx', text: a[i] }); i++; j++;
    } else if (j >= b.length || (i < a.length && lcs[(i + 1) * w + j] >= lcs[i * w + j + 1])) {
      ops.push({ kind: 'del', text: a[i] }); i++;
    } else {
      ops.push({ kind: 'add', text: b[j] }); j++;
    }
  }
  return hunks(ops);
}

// fileLines is a file's lines. An empty file has none, and the line end
// after the last line ends that line rather than starting another, so
// neither is drawn as a line nobody wrote. Two files that differ only in
// that last line end have the same lines, and show no diff. Mirrors
// fileLines in internal/tui/diff.go.
function fileLines(text) {
  const s = String(text ?? '');
  if (s === '') return [];
  return (s.endsWith('\n') ? s.slice(0, -1) : s).split('\n');
}

// hunks keeps each change with one shared line on either side, drops the
// shared lines before the first change and after the last, and counts
// the rest in a gap row, unless the rest is one line, which is shown. No
// change at all is no rows. Mirrors diffHunks in internal/tui/diff.go.
function hunks(ops) {
  const changed = ops.map((o) => o.kind !== 'ctx');
  if (!changed.some(Boolean)) return [];
  const keep = ops.map((o, k) => changed[k] || changed[k - 1] === true || changed[k + 1] === true);
  const first = keep.indexOf(true);
  const last = keep.lastIndexOf(true);
  // One shared line between two kept ones is shown, not counted: the
  // count would take its row.
  for (let k = first + 1; k < last; k++) {
    if (!keep[k] && keep[k - 1] && keep[k + 1]) keep[k] = true;
  }
  const out = [];
  let skipped = 0;
  for (let k = first; k <= last; k++) {
    if (keep[k]) {
      if (skipped > 0) {
        out.push({ kind: 'gap', text: `⋯ ${skipped} unchanged line${skipped === 1 ? '' : 's'}` });
        skipped = 0;
      }
      out.push(ops[k]);
    } else {
      skipped++;
    }
  }
  return out;
}

// editDiffForTool decides whether a finished tool call gets a diff, and
// what it shows. name and inputJSON come from the tool.end event, which
// carries the call's arguments next to its result (see turn.go); result
// is the result text, read only for the created/replaced distinction
// write.go draws; before is a replaced file's old text, when the event
// carried it.
export function editDiffForTool(name, inputJSON, result, before) {
  let input;
  try { input = JSON.parse(inputJSON || '{}'); } catch { return null; }
  if (!input || typeof input !== 'object') return null;
  if (name === 'edit') {
    if (typeof input.old_string !== 'string' || typeof input.new_string !== 'string') return null;
    return diffLines(input.old_string, input.new_string);
  }
  if (name === 'write_file') {
    if (typeof input.content !== 'string') return null;
    // A replaced file, with what it held: the lines that changed.
    if (typeof before === 'string') return diffFileLines(before, input.content);
    // A created file's whole content is the change, shown as added. A
    // replaced file whose old text was not carried (too large, not text,
    // or a log from before v0.184.0) gets no diff.
    if (!/^created /.test(String(result ?? ''))) return null;
    // The file's lines, as a replaced file's are counted.
    const lines = fileLines(input.content);
    if (lines.length > diffMaxInputLines) return null;
    return lines.map((text) => ({ kind: 'add', text }));
  }
  return null;
}
