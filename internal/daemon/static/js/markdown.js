import { escapeHtml } from './format.js';
import { highlightCode } from './highlight.js';
import { newTexDocument, texSnapshot, texToMathML } from './tex.js';

// renderMarkdown turns model output into safe HTML for display. It is
// deliberately small (no dependency, this is a fully offline app) and
// covers what models actually produce in practice: fenced/inline code,
// headers, bold/italic, links, block quotes, lists, and a rule. It is
// re-run on the full buffer for every streamed delta, so it also has to
// tolerate a mid-render document (an unclosed fence, a half-typed link)
// without throwing or leaking unescaped input — every code path below
// escapes raw text before it is placed in the output, never after.
export function renderMarkdown(src) {
  // 1. Pull out fenced code blocks first so nothing else touches their
  // contents, replacing each with a placeholder token to splice back in
  // at the end. An unterminated trailing fence (still streaming) is
  // rendered as-is rather than left as literal ``` markers.
  //
  // The placeholder uses U+0000 (a control character no model output
  // will ever contain) rather than bare digits — a plain " 3 " collided
  // with any model text that happened to contain a bare number after a
  // code block, silently splicing the wrong block (or the literal string
  // "undefined") into the rendered output.
  //
  // Control characters (but tab and the line ends) are taken out of what
  // the model wrote first. Every placeholder here is made of them, and one
  // the model wrote itself would otherwise be read as a placeholder:
  // spliced back as "undefined", or as another span's HTML in a place
  // that span was never meant to be. The rest show as nothing, so they
  // can only hide what an address or a link's text says.
  const blocks = [];
  const placeholder = (i) => `\u0000${i}\u0000`;
  let text = String(src).replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f]/g, '').replace(/```([^\n`]*)\n([\s\S]*?)(```|$)/g, (_, lang, code) => {
    // The language names a class and nothing else.
    const name = lang.trim().replace(/[^\w+#.-]/g, '');
    const cls = name ? ` class="language-${name}"` : '';
    // Code is highlighted, not merely escaped: highlightCode escapes
    // every span itself, so raw code never reaches the output.
    const html = `<pre><code${cls}>${highlightLinked(code.replace(/\n$/, ''), name)}</code></pre>`;
    blocks.push(html);
    return placeholder(blocks.length - 1);
  });

  // 2. Escape everything else as plain text now, before any markup is
  // introduced, so nothing the model wrote can inject an element.
  text = escapeHtml(text);

  // 3. Inline code spans. Held aside behind their own placeholder rather
  // than emitted as <code> here, for the same reason as the fences: what
  // is inside one is not markdown. A pipe in `a|b` would otherwise be
  // read as a table cell boundary further down and split the <code> tag
  // across two cells.
  // Each span three ways: as drawn, with its addresses linked; as drawn
  // inside a link, without them; and its text, for inline() to read.
  const spans = [];
  codeSpans = spans;
  const spanToken = (i) => `\u0001${i}\u0001`;
  // Double-backtick spans first: they may hold single backticks
  // inside (that is their whole point), and the single-backtick pass
  // below would otherwise eat the inner pair and leave the outers.
  text = text.replace(/``((?:[^`]|`[^`])*?)``/g, (whole, code) => {
    spans.push({ html: `<code>${linkify(code)}</code>`, plain: `<code>${code}</code>`, text: code, raw: whole });
    return spanToken(spans.length - 1);
  });
  // A backtick after a backslash is escaped, as in CommonMark, and opens
  // nothing: \`a is TeX's grave accent in a formula. A closing backtick
  // closes after one: `C:\` is a code span. Read in one pass, so a span
  // right after another opens too: `a`\\`b`.
  let coded = '';
  let from = 0;
  // The next line break after a backtick, looked for again only once the
  // scan has passed it: a line of many spans is read once.
  let line = -1;
  const mark = /[\\`]/g;
  for (let m; (m = mark.exec(text)) !== null;) {
    const i = m.index;
    if (m[0] === '\\') {
      mark.lastIndex = i + 2;
      continue;
    }
    const end = text.indexOf('`', i + 1);
    if (end > i + 1 && line <= i) {
      line = text.indexOf('\n', i + 1);
      if (line < 0) line = text.length;
    }
    if (end > i + 1 && line > end) {
      // A double-backtick span inside this one is part of its text, as it
      // was written: a code span holds no markup, and its placeholder
      // would otherwise be left in the output.
      const code = text.slice(i + 1, end).replace(/\u0001(\d+)\u0001/g, (_, k) => spans[+k].raw);
      spans.push({ html: `<code>${linkify(code)}</code>`, plain: `<code>${code}</code>`, text: code, raw: `\`${code}\`` });
      coded += text.slice(from, i) + spanToken(spans.length - 1);
      from = end + 1;
      mark.lastIndex = end + 1;
    }
  }
  text = coded + text.slice(from);

  // 3b. Formulas: \( \), \[ \], $$ $$, a display environment and a $ span
  // with a LaTeX command in it. Held aside like code, and for the same
  // reason: an underscore, an asterisk or a pipe inside one is the
  // formula's, not markdown's. After the code, so a formula written as
  // code stays code; before the lines are split, so a display formula
  // written over several lines is one.
  const maths = [];
  mathSpans = maths;
  text = holdMath(text, maths);

  // 4. Block-level constructs, line by line: headers, quotes, rules,
  // and list runs (consecutive - / * / N. lines become one <ul>/<ol>).
  const lines = text.split('\n');
  const out = [];
  let listTag = null; // 'ul' | 'ol' | null — the list currently open
  const closeList = () => { if (listTag) { out.push(`</${listTag}>`); listTag = null; } };
  // para collects the consecutive plain lines of one paragraph. Markdown
  // ends a paragraph at a blank line or a block construct, not at every
  // newline — a model that hard-wraps its prose at 80 columns writes one
  // paragraph across six lines, and emitting a <p> per line turned that
  // into six paragraphs with a margin between each.
  let para = [];
  const closePara = () => {
    if (para.length === 0) return;
    out.push(`<p>${inline(para.join(' '))}</p>`);
    para = [];
  };
  const endBlock = () => { closePara(); closeList(); };
  for (let ln = 0; ln < lines.length; ln++) {
    const line = lines[ln];
    // A table is the one construct here that cannot be recognised from
    // its own line: "| a | b |" is only a header if the line after it is
    // a delimiter row. So it is checked first, with a look-ahead, and it
    // consumes as many rows as follow.
    const consumed = tableAt(lines, ln, out, endBlock);
    if (consumed > 0) { ln += consumed - 1; continue; }
    const h = line.match(/^(#{1,6})\s+(.*)$/);
    const bullet = line.match(/^[-*]\s+(.*)$/);
    const numbered = line.match(/^\d+\.\s+(.*)$/);
    const quote = line.match(/^&gt;\s?(.*)$/);
    const isPlaceholder = /^\u0000\d+\u0000$/.test(line);
    const mathLine = line.match(/^\s*\u0004(\d+)\u0004\s*$/);
    const displayMath = mathLine && maths[+mathLine[1]].block;
    if (isPlaceholder) {
      // A spliced-in code block: pass the line through untouched rather
      // than wrapping it in <p>, which would nest <pre> inside <p>.
      endBlock();
      out.push(line);
    } else if (displayMath) {
      // A display formula on its own line is a block. Straight after a
      // list item, with no blank line between, it belongs to that item:
      // ending the list there restarted a numbered list at 1.
      if (listTag && para.length === 0 && out[out.length - 1].endsWith('</li>')) {
        out[out.length - 1] = out[out.length - 1].slice(0, -'</li>'.length) + displayMath + '</li>';
      } else {
        endBlock();
        out.push(displayMath);
      }
    } else if (h) {
      endBlock();
      out.push(`<h${h[1].length}>${inline(h[2])}</h${h[1].length}>`);
    } else if (/^(-{3,}|\*{3,})$/.test(line.trim())) {
      endBlock();
      out.push('<hr>');
    } else if (bullet) {
      closePara();
      if (listTag !== 'ul') { closeList(); out.push('<ul>'); listTag = 'ul'; }
      out.push(`<li>${inline(bullet[1])}</li>`);
    } else if (numbered) {
      closePara();
      if (listTag !== 'ol') { closeList(); out.push('<ol>'); listTag = 'ol'; }
      out.push(`<li>${inline(numbered[1])}</li>`);
    } else if (quote) {
      endBlock();
      out.push(`<blockquote>${inline(quote[1])}</blockquote>`);
    } else if (line.trim() === '') {
      // A blank line ends whatever was open. Nothing is emitted for it:
      // the gap between blocks is the margin the stylesheet gives them.
      endBlock();
    } else {
      closeList();
      para.push(line);
    }
  }
  endBlock();
  text = out.join('\n');

  // 5. Splice the code back in, inline spans and fenced blocks alike,
  // and the formulas.
  text = text.replace(/\u0004(\d+)\u0004/g, (_, i) => maths[+i].inline);
  text = text.replace(/\u0001(p?)(\d+)\u0001/g, (_, plain, i) => (plain ? spans[+i].plain : spans[+i].html));
  text = text.replace(/\u0000(\d+)\u0000/g, (_, i) => blocks[+i]);
  return text;
}

// splitCells breaks one table row into its cells.
//
// Written out rather than done with a split(): a cell may contain an
// escaped pipe ("\\|"), and the regex that expresses that needs a
// lookbehind, which Safari only learned in 16.4 — this has to run in
// whatever WKWebView the machine came with.
function splitCells(row) {
  const cells = [];
  let cur = '';
  for (let i = 0; i < row.length; i++) {
    if (row[i] === '\\' && row[i + 1] === '|') { cur += '|'; i++; continue; }
    if (row[i] === '|') { cells.push(cur); cur = ''; continue; }
    cur += row[i];
  }
  cells.push(cur);
  // The leading and trailing pipes are conventional, not structural, so
  // the empty cells they produce are dropped — "| a | b |" is two cells,
  // not four.
  if (cells.length && cells[0].trim() === '') cells.shift();
  if (cells.length && cells[cells.length - 1].trim() === '') cells.pop();
  return cells.map((c) => c.trim());
}

// alignments reads a delimiter row, returning one alignment per column,
// or null if the row is not a delimiter row at all. That second job is
// what decides whether the line above it was a table header.
function alignments(row) {
  if (row.indexOf('|') === -1 && row.indexOf('-') === -1) return null;
  const cells = splitCells(row);
  if (cells.length === 0) return null;
  const out = [];
  for (const cell of cells) {
    if (!/^:?-+:?$/.test(cell)) return null;
    const left = cell.startsWith(':');
    const right = cell.endsWith(':') && cell.length > 1;
    out.push(left && right ? 'center' : right ? 'right' : left ? 'left' : '');
  }
  return out;
}

// tableAt renders a GFM table starting at lines[i], returning how many
// lines it consumed (0 if there is no table here).
//
// Models produce tables constantly — comparisons, option lists, API
// summaries — and without this they arrived as a wall of pipes and
// dashes, which is both unreadable and a visible sign the renderer does
// not understand its own input.
function tableAt(lines, i, out, endBlock) {
  const header = lines[i];
  if (i + 1 >= lines.length || header.indexOf('|') === -1) return 0;
  const align = alignments(lines[i + 1]);
  if (!align) return 0;

  const head = splitCells(header);
  if (head.length === 0) return 0;

  endBlock();
  const cell = (tag, text, col) => {
    const a = align[col] || '';
    return `<${tag}${a ? ` style="text-align:${a}"` : ''}>${inline(text)}</${tag}>`;
  };

  const rows = [];
  rows.push(`<thead><tr>${head.map((c, n) => cell('th', c, n)).join('')}</tr></thead>`);

  let n = i + 2;
  const body = [];
  for (; n < lines.length; n++) {
    const row = lines[n];
    // A blank line, or a line with no pipe in it, ends the table. Both
    // are how a model actually stops writing one.
    if (row.trim() === '' || row.indexOf('|') === -1) break;
    const cells = splitCells(row);
    // Ragged rows are padded or truncated to the header's width rather
    // than rejected: a model miscounting one row should cost that row's
    // shape, not the whole table's rendering.
    const padded = head.map((_, c) => cells[c] === undefined ? '' : cells[c]);
    body.push(`<tr>${padded.map((c, col) => cell('td', c, col)).join('')}</tr>`);
  }
  if (body.length) rows.push(`<tbody>${body.join('')}</tbody>`);

  // Wrapped so a wide table scrolls inside the transcript instead of
  // stretching it — the transcript is a fixed column between two panels.
  out.push(`<div class="table-wrap"><table>${rows.join('')}</table></div>`);
  return n - i;
}

// A symbol the model wrote as LaTeX, unwrapped to the character.
//
// Some models — Gemma is the one this was reported for — write arrows and
// symbols as `$\rightarrow$` and names as `$\text{Bla}$`, in running
// text. Those read better as the character in the paragraph's own type
// than as a formula, so a $ span that is nothing but such symbols becomes
// its text (unwrapSymbols), and any other formula is drawn (js/tex.js).
// The models are also asked not to (see internal/agent/quirks.go): the
// terminal cannot draw a formula at all.
//
// Only commands with an obvious plain-text equivalent are translated, so
// nothing is invented for the ones that do not have one.
const mathSymbols = {
  // Arrows.
  rightarrow: '→', to: '→', longrightarrow: '→', Rightarrow: '⇒', implies: '⇒',
  leftarrow: '←', gets: '←', Leftarrow: '⇐', leftrightarrow: '↔', Leftrightarrow: '⇔',
  uparrow: '↑', downarrow: '↓', mapsto: '↦',
  // Operators and relations. `sim` is the one this list was missing:
  // "$S1 \\sim S6$" is how a model writes "S1 ~ S6", and a range like
  // that is far more common in ordinary prose than any actual formula.
  sim: '∼', simeq: '≃', propto: '∝', cong: '≅',
  times: '×', cdot: '·', div: '÷', pm: '±', mp: '∓', ast: '∗', star: '⋆',
  le: '≤', leq: '≤', ge: '≥', geq: '≥', ne: '≠', neq: '≠',
  ll: '≪', gg: '≫', approx: '≈', equiv: '≡',
  in: '∈', notin: '∉', subset: '⊂', subseteq: '⊆', supset: '⊃', supseteq: '⊇',
  cup: '∪', cap: '∩', setminus: '∖', emptyset: '∅', varnothing: '∅',
  forall: '∀', exists: '∃', neg: '¬', land: '∧', lor: '∨', therefore: '∴', because: '∵',
  infty: '∞', partial: '∂', nabla: '∇', deg: '°', prime: '′',
  ldots: '…', dots: '…', cdots: '⋯', bullet: '•', circ: '∘',
  perp: '⊥', parallel: '∥', angle: '∠', triangle: '△', square: '□',
  // Greek, lower and upper. A model naming a variable α writes \\alpha.
  alpha: 'α', beta: 'β', gamma: 'γ', delta: 'δ', epsilon: 'ε', varepsilon: 'ε',
  zeta: 'ζ', eta: 'η', theta: 'θ', vartheta: 'ϑ', iota: 'ι', kappa: 'κ',
  lambda: 'λ', mu: 'μ', nu: 'ν', xi: 'ξ', pi: 'π', rho: 'ρ', sigma: 'σ',
  tau: 'τ', upsilon: 'υ', phi: 'φ', varphi: 'φ', chi: 'χ', psi: 'ψ', omega: 'ω',
  Gamma: 'Γ', Delta: 'Δ', Theta: 'Θ', Lambda: 'Λ', Xi: 'Ξ', Pi: 'Π',
  Sigma: 'Σ', Upsilon: 'Υ', Phi: 'Φ', Psi: 'Ψ', Omega: 'Ω',
  // Spacing commands, which carry no meaning outside a formula.
  quad: ' ', qquad: ' ', thinspace: ' ', space: ' ',
};

// \text{x}, \mathrm{x}, \mathbf{x}: the braces are the markup and the
// contents are the words. They nest — \mathbf{\text{ vs }} is one phrase
// wrapped twice — and a single pass can only take the innermost pair,
// which leaves a \mathbf behind and makes the whole formula look like real
// maths to the test at the end. So strip until nothing changes.
function stripFontCommands(s) {
  const font = /\\(?:text|textbf|textit|textrm|textsf|texttt|mathrm|mathbf|mathit|mathsf|mathtt|mathcal|boldsymbol|operatorname)\{([^{}]*)\}/g;
  for (let i = 0; i < 8; i++) {
    const next = s.replace(font, '$1');
    if (next === s) break;
    s = next;
  }
  return s;
}

// unwrapSymbols returns the text of a $ span's escaped body when it is
// only symbols and words, or null when it is a formula.
function unwrapSymbols(body) {
  let out = stripFontCommands(body)
    .replace(/\\([a-zA-Z]+)/g, (cmd, name) => (Object.prototype.hasOwnProperty.call(mathSymbols, name) ? mathSymbols[name] : cmd))
    // Escaped punctuation, which is only escaped because it was inside
    // maths. Deliberately not & or #: this text has already been through
    // escapeHtml, and putting a bare & back would undo that.
    .replace(/\\([%_])/g, '$1')
    // Thin spaces: \, \; \! and a backslash-space are all spacing
    // inside a formula and nothing outside one.
    .replace(/\\[,;!:> ]/g, ' ')
    .replace(/ +/g, ' ');
  out = out.trim();
  // A backslash left over is a command with no plain form, or a ^ or _
  // is a script: this is a formula.
  return /[\\^_]/.test(out) ? null : out;
}

const mathToken = (i) => `\u0004${i}\u0004`;
// bareURL, anchored where the scan stands. Made on first use: bareURL is
// declared further down this module.
let urlAt = null;
// The environments a model writes as a display of their own, without
// \[ \] around them. Only at the start of a line: in a sentence,
// "\begin{align}" is more likely to be about the environment.
const displayEnv = /\\begin\{((?:equation|align|alignat|gather|multline|flalign|eqnarray)\*?)\}/y;

// A $$ pair is a display formula unless it holds words and nothing of
// maths: in "echo $$; echo $$" it is a shell's process id twice. Anything
// but letters, spaces and punctuation of prose (, . ; : ' " ? ! and the
// CJK marks) is maths. Two letters of a script that is not Latin or
// Greek are a word: Korean, Japanese and Chinese prose stays text. Latin
// words need two, one of three letters: x y is a product. The text
// arrives escaped, so it is read back first: the shell's is prose.
const PROSE = /^[\p{L}\p{M}\s,.;:'"?!\u3000-\u303f\uff01\uff08\uff09\uff0c\uff1a\uff1b\uff1f]*$/u;
const looksLikeMaths = (written) => {
  const body = unescapeHtml(written);
  if (!PROSE.test(body)) return true;
  if (/[^\p{Script=Latin}\p{Script=Greek}\P{L}]{2}/u.test(body)) return false;
  return !/[A-Za-z]{3}/.test(body) || body.trim().split(/\s+/).length < 2;
};
// A citation marker: \[1\], \[2, 3\], \[4–6\], \[citation needed\].
// A range has no spaces, as \[10 - 3\] is a subtraction, and a note has a
// word of four letters, as \[x y\] is a product.
const citation = /^(?:[0-9]+(?:\s*,\s*[0-9]+|[–-][0-9]+)*|(?=.*[A-Za-z]{4})[A-Za-z]+(?: [A-Za-z]+)+)$/;

// atLineStart says whether only spaces and tabs come before i on its
// line. It looks back only over those, so a line of a thousand \b costs
// a thousand steps, not a million.
function atLineStart(t, i) {
  let k = i - 1;
  while (k >= 0 && (t[k] === ' ' || t[k] === '\t')) k--;
  return k < 0 || t[k] === '\n';
}

// closeAt finds where a formula that opened before i closes: the index
// of closer, or -1. It does not cross a code placeholder or a blank line
// (a formula does not run on past its paragraph), nor, unless lines is
// set, a line end. A backslash and the character after it are one: \\
// and \$ close nothing. stop.at is set to where a search that finds
// nothing stopped.
function closeAt(t, i, closer, lines, stop) {
  let j = i;
  for (; j < t.length; j++) {
    if (t.startsWith(closer, j)) return j;
    const c = t[j];
    if (c === '\\') { j++; continue; }
    if (c < '\u0005') break;
    if (c === '\n') {
      if (!lines) break;
      let k = j + 1;
      while (t[k] === ' ' || t[k] === '\t') k++;
      if (t[k] === '\n') break;
    }
  }
  stop.at = j;
  return -1;
}

// holdMath replaces each formula in escaped text with a placeholder and
// puts what it is drawn as in maths: the <math> element, inline and as a
// block. A formula js/tex.js cannot read is held as the text it was, so
// markdown does not take its underscores for emphasis either.
//
// The $ rules are Pandoc's, so a dollar is a dollar unless it plainly
// opens a formula: a $ span opens on a $ with no space after it, closes
// on the next $ on the line with no space before it and no digit after
// it, and holds a LaTeX command. "$5 and $10" and "$PATH:$HOME" are not
// formulas. A $ span the converter shows a command in by name is not
// drawn either: a dollar is ambiguous, and \( \) is not.
//
// The formulas of one reply are one document, as on a LaTeX page: a
// macro one of them defines with \gdef is there for the ones after it,
// equations are numbered through the reply, and \ref finds a \label in
// any of them, the ones after it included.
// The converter answers null for what it cannot read. A fault in it is
// shown the same way, as the formula's source, and never stops the reply
// from being drawn.
function drawTex(src, display, doc) {
  try {
    return texToMathML(src, display, doc);
  } catch {
    return null;
  }
}

function holdMath(t, maths) {
  let out = '';
  let last = 0;
  const doc = newTexDocument();
  // The formulas with a \ref to a label not yet seen, and the document as
  // it stood before each: drawn again at the end, with every label.
  const later = [];
  const hold = (start, end, src, display, dollar) => {
    // A formula over several lines of a block quote: the lines after the
    // first carry the quote's > markers, which are not the formula's.
    // As many as the first line has: in "> > 0" the second is the formula's.
    // Looked for only in a formula over several lines, so a line of many
    // formulas is not read back to its start for each.
    if (src.includes('\n')) {
      const depth = (/^(?:[ \t]*&gt;)*/.exec(t.slice(t.lastIndexOf('\n', start - 1) + 1, start))[0].match(/&gt;/g) || []).length;
      if (depth > 0) src = src.replace(new RegExp(`\\n(?:[ \\t]*&gt;[ \\t]?){0,${depth}}`, 'g'), '\n');
    }
    let block = null;
    let html = dollar ? unwrapSymbols(src) : null;
    if (html === null) {
      // Null once the reply has spent its share of work: the formula is
      // shown as written.
      const before = texSnapshot(doc);
      const ml = before === null ? null : drawTex(unescapeHtml(src), display, doc);
      if (ml !== null && !(dollar && ml.includes('tex-unknown'))) {
        html = ml;
        if (display) block = `<div class="math-display">${ml}</div>`;
        if (doc.unresolved) later.push({ index: maths.length, src, display, dollar, before });
      } else {
        // A $ span that turns out not to be drawn leaves the document as
        // it found it.
        if (before !== null) Object.assign(doc, before);
      }
    }
    if (html === null) {
      html = t.slice(start, end);
      if (display) block = `<p>${html}</p>`;
    }
    maths.push({ inline: html, block });
    out += t.slice(last, start) + mathToken(maths.length - 1);
    last = end;
  };
  // A closer not found after one opener is not found after a later one
  // either, short of where that search stopped: ten thousand \[ with no
  // \] would otherwise search the rest of the reply ten thousand times.
  const missing = new Map();
  const close = (from, closer, lines) => {
    const key = (lines ? 'n' : 'l') + closer;
    if (from <= (missing.get(key) ?? -1)) return -1;
    const stop = {};
    const end = closeAt(t, from, closer, lines, stop);
    if (end < 0) missing.set(key, stop.at);
    return end;
  };
  for (let i = 0; i < t.length;) {
    const c = t[i];
    if (c === 'h' && (t.startsWith('http://', i) || t.startsWith('https://', i))) {
      // An address is not a formula, whatever it has in it.
      if (!urlAt) urlAt = new RegExp(bareURL.source, 'uy');
      urlAt.lastIndex = i;
      const m = urlAt.exec(t);
      i += m ? m[0].length : 1;
      continue;
    }
    if (c === '\\') {
      const n = t[i + 1];
      if (n === '(' || n === '[') {
        const end = close(i + 2, n === '(' ? '\\)' : '\\]', true);
        // \[1\] in a sentence is a citation marker with its brackets
        // escaped, as HTML turned into markdown writes it: a display
        // formula of one word or number is not one anybody writes.
        if (end > i + 2 && !(n === '[' && citation.test(t.slice(i + 2, end)))) {
          hold(i, end + 2, t.slice(i + 2, end), n === '[', false);
          i = end + 2;
          continue;
        }
      }
      if (n === 'b' && atLineStart(t, i)) {
        displayEnv.lastIndex = i;
        const m = displayEnv.exec(t);
        if (m) {
          const endTag = `\\end{${m[1]}}`;
          const end = close(i + m[0].length, endTag, true);
          if (end >= 0) {
            hold(i, end + endTag.length, t.slice(i, end + endTag.length), true, false);
            i = end + endTag.length;
            continue;
          }
        }
      }
      i += 2;
      continue;
    }
    if (c === '$' && t[i + 1] === '$') {
      // Three dollars or more are text, a price tier, and so is a $$ that
      // runs into them: $$ to $$$.
      if (t[i + 2] === '$') {
        while (t[i] === '$') i++;
        continue;
      }
      const end = close(i + 2, '$$', true);
      if (end > i + 2 && t[end + 2] !== '$' && looksLikeMaths(t.slice(i + 2, end))) {
        hold(i, end + 2, t.slice(i + 2, end), true, false);
        i = end + 2;
      } else {
        i += 2;
      }
      continue;
    }
    if (c === '$') {
      const end = /\s/.test(t[i + 1] || ' ') ? -1 : close(i + 1, '$', false);
      if (end < 0 || /\s/.test(t[end - 1]) || /[0-9]/.test(t[end + 1] || '')) {
        // No closer, or one that is not: this $ is a dollar, and the next
        // one may still open a formula.
        i++;
        continue;
      }
      const body = t.slice(i + 1, end);
      if (/\\[A-Za-z]/.test(body)) hold(i, end + 1, body, false, true);
      // A pair that holds no command is two dollars: neither opens one.
      i = end + 1;
      continue;
    }
    i++;
  }
  for (const { index, src, display, dollar, before } of later) {
    const again = { ...newTexDocument(), ...before, labels: new Map([...before.labels, ...doc.labels]), work: doc.work, output: doc.output };
    const ml = drawTex(unescapeHtml(src), display, again);
    doc.work = again.work;
    // A $ span is held to the same rule as on the first pass: one with a
    // command drawn by name stays as the first pass drew it.
    if (ml === null || (dollar && ml.includes('tex-unknown'))) continue;
    doc.output = again.output;
    maths[index] = { inline: ml, block: display ? `<div class="math-display">${ml}</div>` : null };
  }
  return out + t.slice(last);
}

// Underscores inside a word are part of the word, not emphasis.
//
// This is CommonMark's rule and it is the one that matters most here,
// because the text being rendered is a coding assistant's: read_file,
// task_tool.go and auto_compact_percent are written in prose constantly,
// and `_([^_]+)_` matched straight through them. "read_file_contents"
// rendered as "readfilecontents" with the middle in italics — the
// underscore is what makes an identifier an identifier, and deleting it
// silently produces a name that does not exist.
//
// The pair does not have to be inside one word to do damage. The closing
// _ is found wherever the next one is, so "call read_file then
// write_file now" came back as one italic run across the middle of the
// sentence with two underscores gone.
//
// Asterisks are left as they were: *foo* intraword is also legal
// CommonMark, and nothing writes one by accident the way every codebase
// writes snake_case.
//
// Written as a captured leading character rather than a lookbehind,
// which Safari only learned in 16.4 — and an unsupported group in a
// regex literal is a parse error, so the whole module would fail to load
// rather than one span rendering oddly. The classes are Unicode
// (\p{L}\p{N}, needing the u flag) rather than \w, which is ASCII-only:
// with \w a Hangul syllable counts as a non-word character, so
// "식별자_이름_형식" would be italicised by the very rule meant to
// prevent it.
const strongUnderscore = /(^|[^\p{L}\p{N}_])__([^_]+)__(?![\p{L}\p{N}])/gu;
const emUnderscore = /(^|[^\p{L}\p{N}_])_([^_]+)_(?![\p{L}\p{N}])/gu;

// A web address the model wrote, linked wherever it is: in prose, in
// inline code and in a code block. Every one opens in the person's own
// browser: target="_blank" is a new tab in a browser, and the desktop
// window hands it to the system (internal/gui newwindow*.go, and
// js/links.js for the window that has to be told).
//
// Two forms of the one pattern. bareURL reads text already through
// escapeHtml, where a quote or an angle bracket is an entity: it takes
// "&amp;" (an address's own "&") and an apostrophe inside a word
// ("/wiki/Hawai'i"), and stops at any other entity, so two addresses in
// quotes beside each other are two. rawURL reads code before it is
// highlighted, where they are still the characters. Control characters
// end both: the placeholders below are made of them.
const bareURL = /https?:\/\/(?:[^\s<>"'`\u0000-\u001f&]|&amp;|&#39;(?=[\p{L}\p{N}]))+/gu;
const rawURL = /https?:\/\/(?:[^\s<>"'`\u0000-\u001f]|'(?=[\p{L}\p{N}]))+/gu;

// hasHost is whether an address names a host: what follows the last "@"
// of the part before the path is a name of letters, digits, dots and
// hyphens, or an IPv6 address in brackets, with a port or none.
// "https:///", "https://:8080", "https://a@/" and "http://[" do not.
function hasHost(url) {
  const m = /^https?:\/\/([^/?#]*)/i.exec(url);
  if (!m) return false;
  const host = m[1].slice(m[1].lastIndexOf('@') + 1);
  return /^(?:[\p{L}\p{N}](?:[\p{L}\p{N}.-]*[\p{L}\p{N}])?|\[[0-9A-Fa-f:.]+\])(?::\d*)?$/u.test(host);
}

const CLOSES = { ')': '(', ']': '[', '}': '{' };

// splitURL separates an address from what the match took after it:
//
// * a bracket it closes that the address did not open, wherever it is,
//   and everything after it: "(https://a.example),(https://b.example)" is
//   two addresses in brackets, not one with a comma in it;
// * then, from its end, punctuation that ends a sentence (in any script),
//   and a word in another script written onto it.
//
// The last is Korean above all: a particle is written onto the word before
// it, so "https://example.com에서" is the address and "에서", and linking
// all of it opened a host that does not exist. A run of non-ASCII letters
// is cut when it follows an ASCII letter or digit, or punctuation the loop
// would cut. One that follows a "/" is a path segment in that script
// ("/문서/가이드") and is kept; so, unavoidably, is a particle after one.
//
// Returns ['', m] for a match that is no address once that is gone.
export function splitURL(m) {
  let url = m;
  let rest = '';
  const depth = { '(': 0, '[': 0, '{': 0 };
  for (let i = 0; i < url.length; i++) {
    const c = url[i];
    if (c in depth) depth[c] += 1;
    else if (CLOSES[c]) {
      if (depth[CLOSES[c]] === 0) {
        rest = url.slice(i);
        url = url.slice(0, i);
        break;
      }
      depth[CLOSES[c]] -= 1;
    }
  }
  for (;;) {
    // An apostrophe at the end closes a quote, and goes whole: cutting
    // the ";" of "&#39;" would leave half an entity in the link.
    if (url.endsWith('&#39;')) {
      rest = '&#39;' + rest;
      url = url.slice(0, -5);
      continue;
    }
    const last = url.slice(-1);
    // A ";" that ends "&amp;" is the address's own "&", not punctuation.
    if (/[.,;:!?*_~'"。、，．！？：；」』】〉》”’…]/.test(last) && !(last === ';' && url.endsWith('&amp;'))) {
      rest = last + rest;
      url = url.slice(0, -1);
      continue;
    }
    const word = url.match(/[^\x00-\x7f]+$/);
    if (word && /[A-Za-z0-9.,;:!?*_~'")\]}]$/.test(url.slice(0, -word[0].length))) {
      rest = word[0] + rest;
      url = url.slice(0, -word[0].length);
      continue;
    }
    break;
  }
  if (!hasHost(url)) return ['', m];
  return [url, rest];
}

const anchor = (href, body) => `<a href="${href}" target="_blank" rel="noopener noreferrer">${body}</a>`;

// linkMatch is what one match of bareURL becomes: its address, made into
// a link by link(url), then the rest of the match, scanned again for the
// next address a bracket or a quote left in it.
function linkMatch(m, link) {
  const [url, rest] = splitURL(m);
  if (!url) return m;
  return link(url) + rest.replace(bareURL, (r) => linkMatch(r, link));
}

// linkify links every bare address in escaped text.
export function linkify(escaped) {
  return escaped.replace(bareURL, (m) => linkMatch(m, (url) => anchor(url, url)));
}

const unescapeHtml = (s) => s.replace(/&(amp|lt|gt|quot|#39);/g, (_, e) => ({ amp: '&', lt: '<', gt: '>', quot: '"', '#39': "'" }[e]));

// highlightLinked highlights code with its addresses linked whole. They
// are found in the code before highlighting and held aside behind
// placeholders the highlighter passes through untouched (a control
// character around a private-use one: no digit or letter in it for a
// number or keyword rule to colour). Linked after highlighting instead,
// an address was cut wherever the highlighter had put a tag in it: a port
// or a date in its path is a number to a shell highlighter, so
// "http://localhost:8080/api" linked "http://localhost".
function highlightLinked(code, lang) {
  const links = [];
  const hold = (m) => {
    const [url, rest] = splitURL(escapeHtml(m));
    // One private-use character names each, so a block holds as many as
    // there are of them; any after that is left as code.
    if (!url || links.length >= 0x1900) return m;
    links.push(anchor(url, url));
    return `\u0003${String.fromCharCode(0xe000 + links.length - 1)}\u0003${unescapeHtml(rest).replace(rawURL, hold)}`;
  };
  const held = code.replace(rawURL, hold);
  return highlightCode(held, lang).replace(/\u0003([-])\u0003/g, (_, c) => links[c.charCodeAt(0) - 0xe000]);
}

function emphasis(s) {
  return s
    .replace(/\*\*([^*]+)\*\*/g, (_, body) => `<strong>${body}</strong>`)
    .replace(strongUnderscore, (_, pre, body) => `${pre}<strong>${body}</strong>`)
    .replace(/\*([^*]+)\*/g, (_, body) => `<em>${body}</em>`)
    .replace(emUnderscore, (_, pre, body) => `${pre}<em>${body}</em>`);
}

// The inline code spans of the text renderMarkdown is rendering, for
// inline() to read what a span placeholder in a link's text says.
// renderMarkdown runs start to end without yielding, so this is only ever
// the one render's.
let codeSpans = [];
// The formulas, for the same reason: a formula in a link's text is read
// as the characters it draws.
let mathSpans = [];

// inline applies span-level markdown (bold, italic, links) to text that
// has already been through escapeHtml — it only ever matches the plain
// characters left behind (*, _, [, ], (, )), never entities.
//
// Links first, each held aside behind a placeholder, then emphasis: an
// address is full of underscores and asterisks that are not emphasis
// ("/_next/static/", "?q=*"), and the emphasis rules would cut it up. The
// text of a [text](address) link still gets its emphasis, except an
// address written in it, which is held aside the same way.
//
// The address of [text](address) is held to what a bare one is: the
// same characters, so a placeholder for a code span or a code block
// (spliced back after this runs) can never land inside href="...", where
// its quotes would end the attribute and start others, and a host.
// Brackets in it balance ("/wiki/Function_(mathematics)"). Its text holds
// no code block; inline code in it is drawn without its own links, since
// a link inside a link is not HTML.
//
// A link whose text reads as a web address goes to that address: when
// the text has "://" in it, or starts a word with "www.", and is not the
// address the link opens, the text is shown as written with the address
// it pointed at beside it, each link opening itself.
// [https://good.example](https://evil.example) could otherwise show one
// address and open another, and the text is what a page the model read
// can write. The text is read as a reader sees it: inline code as its
// text, a formula as the characters it draws, entities read, width
// variants folded ("／" is "/"), a slash that only looks like one taken
// as one, and what shows as nothing (a zero-width space, a soft hyphen,
// a direction mark) taken out. So none of those, nor emphasis or case,
// hides "://" from the check. A heuristic
// like any reading of what text looks like: a script whose letters look
// like a Latin address's ("һttps") is not caught.
const URL_CHAR = `(?:[^\\s()<>"'\`\\u0000-\\u001f&]|&amp;|&#39;(?=[\\p{L}\\p{N}]))`;
const bracketLink = new RegExp(`\\[([^\\]\\u0000]+)\\]\\((https?:\\/\\/(?:${URL_CHAR}|\\(${URL_CHAR}*\\))+)\\)`, 'gu');

const asRead = (v) => v.normalize('NFKC')
  .replace(/\p{Default_Ignorable_Code_Point}/gu, '')
  .replace(/[\u2044\u2215\u29f8]/g, '/')
  .trim();
const visibleText = (t) => asRead(unescapeHtml(t
  .replace(/\u0001(\d+)\u0001/g, (_, i) => (codeSpans[+i] ? codeSpans[+i].text : ''))
  .replace(/\u0004(\d+)\u0004/g, (_, i) => (mathSpans[+i] ? mathSpans[+i].inline.replace(/<[^>]*>/g, '') : ''))));
const readsAsAddress = (v) => v.includes('://') || /(?:^|\s)www\./i.test(v);

export function inline(s) {
  const links = [];
  const keep = (html) => {
    links.push(html);
    return `\u0002${links.length - 1}\u0002`;
  };
  const bare = (m) => linkMatch(m, (url) => keep(anchor(url, url)));
  const out = s
    .replace(bracketLink, (whole, t, u) => {
      if (!hasHost(u)) return whole;
      // A code block is never a link's text, inside inline code included:
      // the block's own links would be links inside this one, and the
      // address check below would read its placeholder, not its text.
      if (t.replace(/\u0001(\d+)\u0001/g, (_, i) => (codeSpans[+i] ? codeSpans[+i].text : '')).includes('\u0000')) return whole;
      const shown = visibleText(t);
      if (readsAsAddress(shown)) {
        // The address itself, as written or in bold: a link to it.
        const target = asRead(unescapeHtml(u)).replace(/\/$/, '');
        const unbolded = visibleText(emphasis(t).replace(/<[^>]*>/g, ''));
        if (shown.replace(/\/$/, '') === target || unbolded.replace(/\/$/, '') === target) return keep(anchor(u, u));
        return `${t} (${keep(anchor(u, u))})`;
      }
      const text = t.replace(/\u0001(\d+)\u0001/g, '\u0001p$1\u0001');
      return keep(anchor(u, emphasis(text)));
    })
    .replace(bareURL, bare);
  const restore = (str) => str.replace(/\u0002(\d+)\u0002/g, (_, i) => restore(links[+i]));
  return restore(emphasis(out));
}
