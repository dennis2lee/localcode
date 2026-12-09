'use strict';

// Formulas in a reply: which text renderMarkdown takes for one, and what
// it does with it. What a formula is drawn as is test/webui/tex.test.js;
// this is where one starts and ends, what is never one (code, an address,
// a price, a shell variable), and that markdown leaves its inside alone.

const test = require('node:test');
const assert = require('node:assert/strict');

const { load } = require('./harness');

let app;
test.before(async () => {
  app = await load();
});

const md = (s) => app.renderMarkdown(s);

// A time check passes on the first of five attempts that meets it. Under
// the gate's load one attempt can lose its time slice to another process,
// and did, twice in a row; a cost that grows faster than it should misses
// every attempt.
const eventually = (check) => {
  let last;
  for (let k = 0; k < 5; k++) {
    last = check();
    if (last === true) return;
  }
  assert.fail(last);
};
const mathCount = (html) => (html.match(/<math /g) || []).length;

test('the reported reply is drawn, every formula of it', () => {
  const reply = [
    'Use the arithmetic series formula:',
    '',
    '\\[ \\sum_{i=1}^{n} i = \\frac{n(n+1)}{2} \\]',
    '',
    'For \\(n = 100\\):',
    '',
    '\\[ 1 + 2 + \\cdots + 100 = \\frac{100 \\times 101}{2} = \\boxed{5050} \\]',
    '',
    'In Python: `sum(range(1, 101))` also gives `5050`.',
  ].join('\n');
  const html = md(reply);
  assert.equal(mathCount(html), 3, html);
  assert.ok(!html.includes('\\['), html);
  assert.ok(!html.includes('\\('), html);
  assert.ok(!html.includes('\\frac'), html);
  assert.match(html, /^<p>Use the arithmetic series formula:<\/p>\n<div class="math-display"><math class="tex" display="block">/);
  assert.match(html, /<p>For <math class="tex"><mi>n<\/mi><mo>=<\/mo><mn>100<\/mn><\/math>:<\/p>/);
  assert.match(html, /<code>sum\(range\(1, 101\)\)<\/code>/);
});

test('a display formula over several lines is one block', () => {
  for (const src of [
    '\\[\n\\sum_{i=1}^{n} i\n= 5050\n\\]',
    '$$\n\\sum_{i=1}^{n} i\n= 5050\n$$',
    '\\begin{align*}\na &= b \\\\\nc &= d\n\\end{align*}',
  ]) {
    const html = md(`before\n${src}\nafter`);
    assert.equal(html.split('\n').length, 3, html);
    assert.match(html, /^<p>before<\/p>\n<div class="math-display"><math class="tex" display="block">.*<\/math><\/div>\n<p>after<\/p>$/, src);
  }
});

// A display environment is only one at the start of a line: in a
// sentence it is more likely to be about the environment.
test('a display environment opens only at the start of a line', () => {
  assert.equal(mathCount(md('  \\begin{equation} E = mc^2 \\end{equation}')), 1);
  assert.equal(mathCount(md('use \\begin{equation} x \\end{equation} for that')), 0);
});

test('a display formula inside a sentence is drawn there', () => {
  const html = md('so \\[ x = 1 \\] and on');
  assert.match(html, /^<p>so <math class="tex" display="block">.*<\/math> and on<\/p>$/);
});

// The Pandoc rules: a $ opens with no space after it and closes with no
// space before it and no digit after it, on the same line, and the span
// holds a LaTeX command.
test('a $ span is a formula only when it plainly is one', () => {
  for (const s of [
    'it costs $5 and $10', 'echo $PATH:$HOME', '$PATH:$HOME\\bin$', 'between $1,000 and $2,000',
    'a $ \\alpha $ b', 'price \\$5 and \\$\\alpha$', '$x$ and $y$', '$x^2$', 'cost $\\alpha$5',
    'line $\\alpha\nbeta$', 'C:\\Users\\$x\\y$',
  ]) {
    assert.equal(mathCount(md(s)), 0, s);
  }
  for (const s of ['$x^2 \\le y$', 'it is $\\frac{1}{2}$.', 'costs $5 and $\\alpha^2$', '($\\sqrt{2}$)']) {
    assert.equal(mathCount(md(s)), 1, s);
  }
});

// A dollar is ambiguous and \( \) is not: a $ span the converter does not
// fully know stays text, while \( \) shows the unknown command by name.
test('a $ span with a command the converter does not know stays text', () => {
  assert.equal(md('see $\\foo{x}^2$ here'), '<p>see $\\foo{x}^2$ here</p>');
  assert.match(md('see \\(\\foo{x}^2\\) here'), /<mtext class="tex-unknown">\\foo<\/mtext>/);
});

test('code and addresses are never formulas', () => {
  assert.equal(md('`\\(x\\)` and ``$$y$$``'), '<p><code>\\(x\\)</code> and <code>$$y$$</code></p>');
  assert.equal(mathCount(md('```tex\n\\[ x \\]\n$$ y $$\n```')), 0);
  assert.equal(mathCount(md('see https://example.com/a\\(b\\)c and [x](https://example.com/$\\alpha$)')), 0);
  // A formula does not run into code: the code stays code.
  assert.equal(mathCount(md('\\( a `b` \\)')), 0);
  assert.match(md('\\( a `b` \\)'), /<code>b<\/code>/);
});

test('markdown does not reach inside a formula', () => {
  // The second is not TeX (a double subscript) and is shown as written:
  // still without the emphasis markdown would read in it.
  const html = md('\\(a_1 * b_2 * c_{x_y}\\) and \\(__init__\\)');
  assert.ok(!/<em>|<strong>/.test(html), html);
  assert.equal(mathCount(html), 1);
  assert.ok(html.includes('\\(__init__\\)'), html);
  // A pipe in a formula is not a table cell boundary.
  const table = md('| n | value |\n|---|---|\n| \\(|x|\\) | 5 |');
  assert.equal((table.match(/<td>/g) || []).length, 2, table);
  assert.match(table, /<td><math class="tex"><mo stretchy="false">\|<\/mo><mi>x<\/mi><mo stretchy="false">\|<\/mo><\/math><\/td>/);
});

test('a formula that is not finished yet is shown as written', () => {
  // A reply is rendered again on every streamed delta.
  assert.equal(md('so \\[ \\sum_{i=1}^{n}'), '<p>so \\[ \\sum_{i=1}^{n}</p>');
  assert.equal(md('$$ x'), '<p>$$ x</p>');
  // Nor does one run on past its paragraph.
  assert.equal(mathCount(md('\\[ a\n\nb \\]')), 0);
});

test('a formula the converter cannot read is shown as written, without markdown in it', () => {
  assert.equal(md('so \\(\\frac{a_1}{b_2\\) here'), '<p>so \\(\\frac{a_1}{b_2\\) here</p>');
  assert.equal(md('\\[ \\frac{*a*}{b \\]'), '<p>\\[ \\frac{*a*}{b \\]</p>');
});

// A list item's display formula belongs to the item: ending the list
// there would start a numbered list again at 1.
test('a display formula right after a list item stays in the item', () => {
  const html = md('1. Quadratic formula:\n   \\[ x = \\frac{-b}{2a} \\]\n2. Next');
  assert.match(html, /^<ol>\n<li>Quadratic formula:<div class="math-display"><math class="tex" display="block">.*<\/math><\/div><\/li>\n<li>Next<\/li>\n<\/ol>$/);
  // After a blank line the list has ended.
  assert.match(md('- a\n\n\\[ x \\]'), /^<ul>\n<li>a<\/li>\n<\/ul>\n<div class="math-display">/);
});

test('a formula in a heading, a quote or a link text is drawn in place', () => {
  assert.match(md('## Sum \\(\\sum i\\)'), /^<h2>Sum <math class="tex">/);
  assert.match(md('> \\[ x \\]'), /^<blockquote><math class="tex" display="block">/);
  assert.match(md('[\\(x\\)](https://example.com)'), /^<p><a href="https:\/\/example.com"[^>]*><math class="tex"><mi>x<\/mi><\/math><\/a><\/p>$/);
});

test('what the model wrote inside a formula cannot become markup', () => {
  for (const s of [
    '\\( a < b > c \\)', '\\(\\text{<img src=x onerror=alert(1)>}\\)', '$$\\text{"></math><script>x</script>}$$',
    '\\(\\color{red" onclick="x} y\\)', '\\(x\\)\u00040\u0004', '\\[ \u0001 \\]',
  ]) {
    const html = md(s);
    assert.ok(!/<(img|script)/i.test(html), html);
    assert.ok(!/onclick|onerror="/.test(html.replace(/&quot;|&lt;|&gt;/g, '')), html);
    assert.ok(!html.includes('undefined'), html);
  }
});

test('an escaped backslash opens nothing', () => {
  assert.equal(mathCount(md('a \\\\[ b \\\\] c')), 0);
  assert.equal(mathCount(md('a \\\\( b \\\\) c')), 0);
});

// A reply is one document: \gdef reaches the formulas after it, equations
// are numbered through the reply, and \ref finds a \label in any formula
// of it, one further down included.
test('the formulas of one reply are one document', () => {
  const html = md([
    'Define \\(\\gdef\\Rset{\\mathbb{R}} f\\colon \\Rset \\to \\Rset\\), then \\(x \\in \\Rset\\).',
    '',
    'By \\(\\eqref{late}\\):',
    '',
    '\\begin{equation} a = b \\label{early} \\end{equation}',
    '',
    '\\begin{equation} c = d \\label{late} \\end{equation}',
    '',
    'and \\(\\eqref{early}\\).',
  ].join('\n'));
  assert.ok(!html.includes('tex-unknown'), html);
  assert.equal((html.match(/<mi>ℝ<\/mi>/g) || []).length, 3, html);
  assert.match(html, /<p>By <math class="tex"><mtext>\(2\)<\/mtext><\/math>:<\/p>/);
  assert.match(html, /<mtd class="tex-eqno"><mtext>\(1\)<\/mtext><\/mtd>.*<mtd class="tex-eqno"><mtext>\(2\)<\/mtext><\/mtd>/s);
  assert.match(html, /<p>and <math class="tex"><mtext>\(1\)<\/mtext><\/math>\.<\/p>/);
  // Each reply starts again: the macro and the numbers are not carried
  // into the next one.
  const next = md('\\(\\Rset\\)\n\n\\begin{equation} e \\end{equation}');
  assert.match(next, /tex-unknown/);
  assert.match(next, /<mtext>\(1\)<\/mtext>/);
});

// A $ span with a command the converter does not know is left as text,
// and what it defined goes with it.
test('a $ span left as text defines nothing for the formulas after it', () => {
  const html = md('Price $\\gdef\\Q{q}\\foo$ then \\(\\Q\\)');
  assert.match(html, /\$\\gdef\\Q\{q\}\\foo\$/);
  assert.match(html, /<mtext class="tex-unknown">\\Q<\/mtext>/);
});

// A link's text is checked against its address as a reader sees it, a
// formula's characters included: a formula that reads as one address
// does not open another.
test('a formula in a link text is read as the address it shows', () => {
  const html = md('[\\(\\text{https://good.example}\\)](https://evil.example)');
  assert.match(html, /<math class="tex"><mtext>https:\/\/good\.example<\/mtext><\/math> \(<a href="https:\/\/evil\.example"[^>]*>https:\/\/evil\.example<\/a>\)/);
  assert.match(md('[the \\(O(n)\\) bound](https://example.com/a)'), /<a href="https:\/\/example\.com\/a"[^>]*>the <math class="tex">.*<\/math> bound<\/a>/);
});

// renderMarkdown runs on every streamed chunk. An opener with no closer
// is searched for once, not once for every opener before it: 100,000
// characters of them took seconds when each searched the rest.
test('openers without closers cost one search between them', () => {
  for (const s of ['\\('.repeat(50000), '$$x'.repeat(33000), '\\begin{align}\n'.repeat(7000), `x${'\\b'.repeat(150000)}`]) {
    eventually(() => {
      const t0 = performance.now();
      md(s);
      const ms = performance.now() - t0;
      return ms < 2000 || `${JSON.stringify(s.slice(0, 20))}: ${ms} ms`;
    });
  }
});

test('a backtick after a backslash opens no code span', () => {
  assert.equal(md('`a`\\\\`b`'), '<p><code>a</code>\\\\<code>b</code></p>');
  assert.match(md('\\(\\text{\\`a} + \\text{\\`e}\\)'), /<mtext>à<\/mtext><mo>\+<\/mo><mtext>è<\/mtext>/);
  assert.equal(md('`a`, `C:\\Users\\` and `x`'), '<p><code>a</code>, <code>C:\\Users\\</code> and <code>x</code></p>');
});

test('a $$ pair of words, and a citation marker, are not formulas', () => {
  // Anything but words is maths, and so is one Latin word.
  for (const src of ['$$a / b$$', '$$|x|$$', '$$[a, b]$$', '$$a \\\\ b$$', '$$α ≤ β$$', '$$x$$', '$$x y$$',
    '$$Total Cost = Fixed Cost + Variable Cost$$', '$$\nax = by\ncx = dy\n$$']) {
    assert.equal(mathCount(md(src)), 1, src);
  }
  // Words of any script are prose; Greek letters are variables.
  assert.equal(mathCount(md('쉘에서 $$는 현재 프로세스 ID이고, $$는 바뀌지 않는다')), 0);
  assert.equal(mathCount(md('$$ПИД процесса$$')), 0);
  assert.equal(mathCount(md('$$α β$$')), 1);
  // Japanese and Chinese write no spaces, and have marks of their own.
  assert.equal(mathCount(md('シェルで$$は現在のプロセスであり$$は変わらない')), 0);
  assert.equal(mathCount(md('在 bash 中，$$ 是当前进程号，$$ 不会改变')), 0);
  // The text arrives escaped: an apostrophe and quotes are prose, and a
  // prime is maths.
  assert.equal(mathCount(md("In bash, $$ is the shell's PID, and $$ stays the same.")), 0);
  assert.equal(mathCount(md('In bash, echo "$$" prints the PID, and "$$" is the same.')), 0);
  assert.equal(mathCount(md("$$f'$$")), 1);
  // Three dollars are a price tier, and a $$ that runs into them is too.
  for (const src of ['Price range: $$–$$$', 'Price range: $$ to $$$', 'Mid-range ($$ or $$$) places', '$$$x$$$']) {
    assert.equal(mathCount(md(src)), 0, src);
  }
  assert.equal(md('Tiers: $$$ and $$ x^2 $$'), '<p>Tiers: $$$ and <math class="tex" display="block"><msup><mi>x</mi><mn>2</mn></msup></math></p>');
  // A subtraction and a product are not citations.
  assert.equal(mathCount(md('\\[10 - 3\\]')), 1);
  assert.equal(mathCount(md('\\[x y\\]')), 1);
  assert.equal(mathCount(md('see \\[4-6\\]')), 0);
  assert.equal(mathCount(md('echo $HOME; echo $$; echo $$')), 0);
  assert.equal(mathCount(md('In bash, $$ is the PID, and in a subshell $$ stays the parent.')), 0);
  assert.equal(mathCount(md('$$ f(x) $$')), 1);
  assert.equal(mathCount(md('$$ E = mc^2 $$')), 1);
  assert.equal(mathCount(md('Paris is in France.\\[1\\] It has people.\\[2, 3\\] And more.\\[citation needed\\]')), 0);
  assert.equal(mathCount(md('\\[ x \\]')), 1);
  assert.equal(mathCount(md('\\[ \\pi \\]')), 1);
});

test('a formula over the lines of a block quote is one formula', () => {
  const html = md('> \\[\n> x = 1\n> \\]');
  assert.match(html, /^<blockquote><math class="tex" display="block"><mi>x<\/mi><mo>=<\/mo><mn>1<\/mn><\/math><\/blockquote>$/);
  // Only the quote's own markers go: the second > here is the formula's.
  assert.match(md('> \\[\n> x\n> > 0\n> \\]'), /<mi>x<\/mi><mo>&gt;<\/mo><mn>0<\/mn>/);
  // A nested quote may space its markers.
  assert.match(md('>  > \\[\n>  > x\n>  > > 0\n>  > \\]'), /<math class="tex" display="block"><mi>x<\/mi><mo>&gt;<\/mo><mn>0<\/mn><\/math>/);
});

test('a $ pair that holds no command is two dollars, and neither opens a formula', () => {
  assert.equal(md("Set $FOO:$BAR; grep '\\S' ($BAZ)"), "<p>Set $FOO:$BAR; grep &#39;\\S&#39; ($BAZ)</p>");
  assert.equal(mathCount(md('costs $5 and $10')), 0);
});

test('a $ span is held to the unknown-command rule when it is drawn again', () => {
  // The label's tag is read as text, where \nosuch is unknown: drawn
  // again with it, the $ span would carry a red command.
  const html = md('$\\eqref{e}$ and \\(x\\tag{\\nosuch}\\label{e}\\)');
  const first = html.slice(0, html.indexOf(' and '));
  assert.doesNotMatch(first, /tex-unknown/);
});

test('a line of many code spans is read once', () => {
  // 40,000 spans and half a megabyte on one line take about as long as on
  // lines of ten spans: looking for the line's end from each span would
  // read 20 gigabytes. Each is timed at its best of two, in turn.
  const tail = 'y'.repeat(500000);
  eventually(() => {
    let one = Infinity;
    let many = Infinity;
    for (let k = 0; k < 2; k++) {
      let t0 = performance.now();
      const html = md('`a` '.repeat(40000) + tail);
      one = Math.min(one, performance.now() - t0);
      assert.equal((html.match(/<code>a<\/code>/g) || []).length, 40000);
      t0 = performance.now();
      md(`${'`a` '.repeat(10)}\n`.repeat(4000) + tail);
      many = Math.min(many, performance.now() - t0);
    }
    return one < 2.5 * many + 5 || `${one} ms against ${many} ms`;
  });
});

test('a line of many formulas is not read back to its start for each', () => {
  // The same formulas on one line and on lines of their own take about as
  // long. Each is timed at its best of three, the two in turn.
  eventually(() => {
    let one = Infinity;
    let many = Infinity;
    for (let k = 0; k < 3; k++) {
      let t0 = performance.now();
      md('\\(x\\) '.repeat(8000));
      one = Math.min(one, performance.now() - t0);
      t0 = performance.now();
      md('\\(x\\)\n'.repeat(8000));
      many = Math.min(many, performance.now() - t0);
    }
    return one < 2.5 * many + 5 || `${one} ms against ${many} ms`;
  });
});
