'use strict';

// A diff for edit and write_file tool results: before and after, added
// and removed lines marked, collapsed the way tool cards already are.

const test = require('node:test');
const assert = require('node:assert/strict');

const { load } = require('./harness');

function finishEdit(app, id, name, input, content, isError = false, before) {
  app.applyEvent({ type: 'tool.start', data: { tool_use_id: id, name, input: JSON.stringify(input) } });
  const end = { tool_use_id: id, content, is_error: isError };
  if (before !== undefined) end.before = before;
  app.applyEvent({ type: 'tool.end', data: end });
  const rows = app.el('transcript').querySelectorAll('.msg-toolcall');
  return rows[rows.length - 1];
}

test('an edit shows its removed and added lines', async () => {
  const app = await load();
  const row = finishEdit(app, 'e1', 'edit',
    { path: 'main.go', old_string: 'x := 1\n', new_string: 'x := 2\n' },
    'replaced 1 occurrence(s) in main.go');
  const diff = row.querySelector('.todiff');
  assert.ok(diff, 'an edit row has a diff block');
  assert.ok(diff.querySelector('.diff-del'), 'the removed line is marked');
  assert.ok(diff.querySelector('.diff-add'), 'the added line is marked');
  assert.ok(diff.textContent.includes('- x := 1'), diff.textContent);
  assert.ok(diff.textContent.includes('+ x := 2'), diff.textContent);
});

test('the diff starts collapsed and opens with the row', async () => {
  const app = await load();
  // Fifty lines of change must not push the conversation off the
  // screen: the block starts hidden like the detail block beside it.
  const oldLines = Array.from({ length: 50 }, (_, i) => `old ${i}`).join('\n');
  const newLines = Array.from({ length: 50 }, (_, i) => `new ${i}`).join('\n');
  const row = finishEdit(app, 'e1', 'edit',
    { path: 'big.go', old_string: oldLines, new_string: newLines },
    'replaced 1 occurrence(s) in big.go');
  const diff = row.querySelector('.todiff');
  const detail = row.querySelector('.detail');
  assert.equal(diff.hidden, true, 'the diff starts collapsed');
  assert.equal(detail.hidden, true, 'the detail still starts collapsed');
  row.querySelector('.head').fire('click');
  assert.equal(diff.hidden, false, 'opening the row opens the diff');
  assert.equal(detail.hidden, false, 'opening the row opens the detail');
  row.querySelector('.head').fire('click');
  assert.equal(diff.hidden, true, 'closing the row closes the diff again');
});

test('a diff longer than the render bound is cut with its count', async () => {
  const app = await load();
  const oldLines = Array.from({ length: 150 }, (_, i) => `old ${i}`).join('\n');
  const newLines = Array.from({ length: 150 }, (_, i) => `new ${i}`).join('\n');
  const row = finishEdit(app, 'e1', 'edit',
    { path: 'huge.go', old_string: oldLines, new_string: newLines },
    'replaced 1 occurrence(s) in huge.go');
  const diff = row.querySelector('.todiff');
  assert.ok(diff.textContent.includes('more diff lines, not shown'), diff.textContent);
});

test('a created file shows its content as added lines', async () => {
  const app = await load();
  const row = finishEdit(app, 'w1', 'write_file',
    { path: 'new.go', content: 'package main\n\nfunc main() {}\n' },
    'created new.go: 3 line(s), 29 bytes');
  const diff = row.querySelector('.todiff');
  assert.ok(diff, 'a created file has a diff block');
  assert.ok(!diff.querySelector('.diff-del'), 'nothing was removed from a new file');
  assert.ok(diff.textContent.includes('+ package main'), diff.textContent);
});

// A replaced file whose old text was not carried (too large, not text,
// or a log from before v0.184.0): the result carries counts and the
// input only the new text, so the row shows no diff rather than a wrong
// one.
test('a replaced file whose old text was not carried shows no diff', async () => {
  const app = await load();
  const row = finishEdit(app, 'w1', 'write_file',
    { path: 'old.go', content: 'package main\n' },
    'replaced old.go entirely: it had 340 line(s), it now has 1 (13 bytes). Everything the file previously held is gone.');
  assert.equal(row.querySelector('.todiff'), null, 'a replaced file has no diff block');
});

test('a failed edit shows no diff, because nothing changed', async () => {
  const app = await load();
  const row = finishEdit(app, 'e1', 'edit',
    { path: 'main.go', old_string: 'x := 1\n', new_string: 'x := 2\n' },
    'old_string not found in main.go', true);
  assert.equal(row.querySelector('.todiff'), null, 'a failed edit has no diff block');
});

test('other tools get no diff block at all', async () => {
  const app = await load();
  const row = finishEdit(app, 'b1', 'bash', { command: 'go test ./...' }, 'ok');
  assert.equal(row.querySelector('.todiff'), null, 'a bash row has no diff block');
});

test('diff content is text, never an element', async () => {
  const app = await load();
  const row = finishEdit(app, 'e1', 'edit',
    {
      path: 'x.html',
      old_string: '<script>alert(1)</script>\n',
      new_string: '<b>bold</b>\n',
    },
    'replaced 1 occurrence(s) in x.html');
  const html = app.transcript();
  assert.ok(!html.includes('<script>alert'), html);
  assert.ok(!html.includes('<b>bold</b>'), html);
  assert.ok(html.includes('&lt;script&gt;alert(1)&lt;/script&gt;'), html);
});

test('an edit that changed nothing shows no diff', async () => {
  const app = await load();
  const row = finishEdit(app, 'e1', 'edit',
    { path: 'same.go', old_string: 'x := 1\n', new_string: 'x := 1\n' },
    'replaced 1 occurrence(s) in same.go');
  assert.equal(row.querySelector('.todiff'), null, 'identical old and new strings have no diff block');
});

test('diffLines keeps one shared line of context and drops the rest', async () => {
  const app = await load();
  const rows = app.diffLines('a\nb\nOLD\nc\nd', 'a\nb\nNEW\nc\nd');
  // Joined to plain strings first: the rows live in the harness VM's
  // realm, whose Array fails deepStrictEqual against this realm's on
  // prototype alone.
  const kinds = Array.from(rows, (r) => r.kind).join(',');
  assert.equal(kinds, 'ctx,del,add,ctx', kinds);
  assert.equal(Array.from(rows, (r) => r.text).join('\n'), 'b\nOLD\nNEW\nc');
});

// Since v0.184.0 a replaced file's old text rides on the tool.end event
// as "before", and the row diffs the two files line by line: the lines
// that changed, one shared line around each, and the shared lines
// between two changes as a count.
test('a replaced file shows the lines that changed, with the unchanged run between them counted', async () => {
  const app = await load();
  const old = ['package main', '', 'func a() {}', 'line 4', 'line 5', 'line 6', 'line 7', 'func b() {}', ''].join('\n');
  const now = ['package main', '', 'func a() int { return 1 }', 'line 4', 'line 5', 'line 6', 'line 7', 'func b() int { return 2 }', ''].join('\n');
  const row = finishEdit(app, 'w2', 'write_file', { path: 'm.go', content: now },
    'wrote 70 bytes to m.go', false, old);
  const diff = row.querySelector('.todiff');
  assert.ok(diff, 'a replaced file with its old text has a diff block');
  const lines = diff.children.map((c) => c.textContent);
  assert.deepEqual(lines, [
    '  ',
    '- func a() {}',
    '+ func a() int { return 1 }',
    '  line 4',
    '⋯ 2 unchanged lines',
    '  line 7',
    '- func b() {}',
    '+ func b() int { return 2 }',
  ]);
  assert.equal(diff.querySelector('.diff-more').textContent, '⋯ 2 unchanged lines');
});

test('a replaced file written back unchanged shows no diff', async () => {
  const app = await load();
  const row = finishEdit(app, 'w3', 'write_file', { path: 'm.go', content: 'same\n' },
    'wrote 5 bytes to m.go', false, 'same\n');
  assert.equal(row.querySelector('.todiff'), null);
});

test('diffFileLines matches lines across a rewrite and stays inside its bound', async () => {
  const app = await load();
  const { diffFileLines, diffMaxInputLines } = app;
  // A line moved is a removal and an addition, and the lines around it
  // stay shared.
  const rows = diffFileLines('a\nb\nc\nd', 'a\nc\nd\nb');
  // Array.from, not map: the rows were made in the page's realm, and
  // deepEqual takes a cross-realm array for a different structure.
  assert.deepEqual(Array.from(rows, (r) => r.kind), ['ctx', 'del', 'ctx', 'ctx', 'add']);
  // Shared lines before the first change and after the last are dropped
  // silently, as an edit's are; only a run between changes is counted.
  const many = Array.from({ length: 30 }, (_, i) => `l${i}`);
  const changed = many.map((l, i) => (i === 10 ? 'X' : i === 11 ? 'Y' : l));
  assert.deepEqual(Array.from(diffFileLines(many.join('\n'), changed.join('\n')), (r) => r.text),
    ['l9', 'l10', 'l11', 'X', 'Y', 'l12']);
  // One shared line between two kept ones is shown rather than counted,
  // and two are counted.
  assert.deepEqual(Array.from(diffFileLines('a\nb\nc\nd\ne', 'A\nb\nc\nd\nE'), (r) => r.kind),
    ['del', 'add', 'ctx', 'ctx', 'ctx', 'del', 'add']);
  assert.deepEqual(Array.from(diffFileLines('a\nb\nc\nd\ne\nf', 'A\nb\nc\nd\ne\nF'), (r) => r.text),
    ['a', 'A', 'b', '⋯ 2 unchanged lines', 'e', 'f', 'F']);
  // No line nobody wrote: an empty file has none, and the line end after
  // the last line is not one. Found in the v0.184.0 review.
  for (const [old, now, want] of [
    ['', 'hello', ['add']], ['', 'hello\n', ['add']], ['a', '', ['del']], ['a\n', '', ['del']],
    ['a\nb\n', 'a\nc\n', ['ctx', 'del', 'add']],
  ]) {
    assert.deepEqual(Array.from(diffFileLines(old, now), (r) => r.kind), want, `${JSON.stringify(old)} -> ${JSON.stringify(now)}`);
  }
  assert.deepEqual(Array.from(diffFileLines('a\n', 'a')), []);
  const tooLong = Array.from({ length: diffMaxInputLines + 1 }, (_, i) => `${i}`).join('\n');
  assert.equal(diffFileLines(tooLong, 'x'), null);
  assert.equal(diffFileLines('x', tooLong), null);
});

// A created file's lines are counted as a replaced file's are: the line
// end after the last line is no line, and a blank line inside the file is
// one. Found in the second v0.184.0 review.
test('a created file draws no row for the line end after its last line', async () => {
  const app = await load();
  const rows = (content) => Array.from(app.editDiffForTool('write_file', JSON.stringify({ path: 'n.go', content }), 'created n.go'), (r) => `${r.kind}:${r.text}`);
  assert.deepEqual(rows('hello\n'), ['add:hello']);
  assert.deepEqual(rows('package main\n\nfunc main() {}\n'), ['add:package main', 'add:', 'add:func main() {}']);
});
