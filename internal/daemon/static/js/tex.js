import { escapeHtml } from './format.js';
import * as T from './tex-symbols.js';
import { MACROS } from './tex-macros.js';
import { ceToTex, puToTex } from './mhchem.js';

// TeX maths, as a model writes it, drawn as MathML.
//
// Models write formulas in LaTeX for a chat client that renders it:
// \( n = 100 \) inline, \[ \sum_{i=1}^{n} i = \frac{n(n+1)}{2} \] on a
// line of its own. Without this the window showed every backslash and
// brace as typed. js/markdown.js finds the formulas; this turns one into a
// <math> element, which the browser lays out itself (MathML Core: Chromium
// 109 and later, so WebView2, and WebKit, so the macOS window). No library
// and no font is shipped, the same as js/highlight.js: the page is served
// from the binary and asks the network for nothing.
//
// What it reads is what Temml documents as supported
// (https://temml.org/docs/en/supported.html), with Temml's default
// options: the symbols, fonts, accents, environments, colours and sizes;
// macros (\def, \newcommand, \let and the rest); the braket, physics and
// mhchem commands. A command it does not know is shown by name, in the
// error colour, where it stands, and the rest of the formula is drawn.
// That includes the commands Temml leaves to a trusted page (\href, \url,
// \includegraphics, \class, \style and the like), which Temml shows the
// same way. A formula it cannot read at all (braces that do not balance,
// an environment it does not know, \right without \left, a macro that
// expands without end) gives null, and the caller shows the source as it
// was written.
//
// Every character of the source reaches the output through escapeHtml.
// Attribute values come from the tables, or are a colour or a length that
// has been checked against a pattern or computed from numbers.

class TexError extends Error {}

// A formula longer than this is not one a model meant to be drawn, and
// nesting deeper than this is not one either. Both bound the work done on
// every streamed delta, and the depth bounds the recursion. A macro can
// make a short formula long, so expansion has bounds of its own: how many
// expansions, how long the formula may grow, and how much copying one
// formula, and the formulas of one reply between them, may cause. One
// formula may copy what its expansions allow, 1,000 of a 20,000 character
// formula: a sum of 200 \ket is a million. The reply may copy five
// times that, so a formula that fails on its bound leaves the formulas
// after it room to be drawn.
const MAX_LENGTH = 8000;
const MAX_DEPTH = 50;
const MAX_EXPANSIONS = 1000;
const MAX_EXPANDED = 20000;
const MAX_FORMULA_WORK = MAX_EXPANSIONS * MAX_EXPANDED;
const MAX_DOC_WORK = 5 * MAX_FORMULA_WORK;
// A reference drawn costs a parser of its own, as much as copying this
// many characters does.
const REF_WORK = 2000;
// Copying one of the reply's definitions, for the caller to put back,
// costs as much as copying this many characters.
const COPY_WORK = 64;
// What the parsers of one formula read between them: its source, what its
// macros add, and the text of each \text, reference and command drawn by
// a parser of its own. Each has MAX_EXPANDED; this bounds their sum.
const MAX_READ = 5 * MAX_EXPANDED;
// Drawing a table cell costs as much as copying this many characters, so
// tables a formula builds and then fails on are charged to the reply.
const CELL_WORK = 200;
// What the parsers of one reply read between them, failed formulas and
// the second pass included. Reading costs more than copying: a reply of
// short formulas that each expand a long macro and then fail read 7.8
// million characters in 2.7 s.
const MAX_DOC_READ = 5 * MAX_READ;
// The longest command name the parser reads. A formula with a longer one
// is shown as written, so glue need look back no further.
const MAX_NAME = 100;
// What \providecommand learned about a name: built in or not. It depends
// on the name alone. Kept to a thousand names.
const BUILT_IN = new Map();
// What the formulas of one reply may draw between them. Past it the rest
// are shown as written, without being read: forty megabytes of MathML
// from a short reply would be drawn again on every streamed chunk.
const MAX_DOC_OUTPUT = 2000000;
// A table's cells, the empty ones a ruled table fills in counted, and an
// array's column specification after its *{n}{...} repeats: 100 columns
// with a p{width} each fit in it.
const MAX_CELLS = 10000;
const MAX_SPEC = 2000;

const has = (table, key) => Object.prototype.hasOwnProperty.call(table, key);

const GREEK = T.GREEK;
const GREEK_UPPER = { ...T.GREEK_UPPER, ...T.GREEK_UPPER_LATIN };
const ORD = {
  ...T.ORD, ...T.ORD_MORE,
  dprime: '″', trprime: '‴', qprime: '⁗', backdprime: '‶', backtrprime: '‷', hdots: '…',
};
const OP = { ...T.OP, ...T.OP_MORE };
const BIGOP = { ...T.BIGOP, ...T.BIGOP_MORE };
const INTOP = { ...T.INTOP, ...T.INTOP_MORE };
// Ordinary symbols typed as themselves, outside ASCII: ∞ ∂ ⋯.
// A character that is an operator's too (⊥ is \bot and \perp) stays an
// operator, as it was.
const ORD_CHARS = new Set(Object.values(ORD).filter((c) => c.codePointAt(0) > 0x7f
  && !Object.values(OP).includes(c) && !Object.values(BIGOP).includes(c) && !Object.values(INTOP).includes(c)));
const BIGOP_CHARS = new Set(Object.values(BIGOP));
const INTOP_CHARS = new Set(Object.values(INTOP));
const FUNCS = new Set([...T.FUNCS, ...T.FUNCS_MORE]);
const LIMFUNCS = { ...T.LIMFUNCS, ...T.LIMFUNCS_MORE };
const DELIM = { ...T.DELIM, ...T.DELIM_MORE };
const OPENING = new Set([...T.OPENING, ...T.OPENING_MORE]);
const CLOSING = new Set([...T.CLOSING, ...T.CLOSING_MORE]);
// Characters that may follow \left or \big as they are.
const DELIM_CHARS = new Set([...OPENING, ...CLOSING, '|', '‖', '/', '↑', '↓', '↕', '⇑', '⇓', '⇕']);
const OVER = { ...T.OVER, ...T.OVER_MORE };
const UNDER = { ...T.UNDER, ...T.UNDER_MORE };
delete OVER.overbrace;
delete UNDER.underbrace;
const XARROW = { ...T.XARROW, ...T.XARROW_MORE };
const FONT = { ...T.FONT, ...T.FONT_MORE };
const ALPHABET = { ...T.ALPHABET, ...T.ALPHABET_MORE };
const GREEK_ALPHABET = { ...T.GREEK_ALPHABET, ...T.GREEK_ALPHABET_MORE };
const BIG = {};
for (const [k, v] of Object.entries(T.BIG)) for (const side of ['', 'l', 'r', 'm']) BIG[k + side] = v;

// The physics package's bold operators.
const BOLD_OP = { vdot: '⋅', dotproduct: '⋅', cross: '×', cp: '×', crossproduct: '×' };

// The commands that split the group they are in: {a \over b}.
const INFIX = new Set(['over', 'atop', 'above', 'choose', 'brace', 'brack']);

// \displaystyle and its kind, as the attributes of the <mstyle> that
// holds the rest of the list, and the script level each sets.
const STYLE = {
  displaystyle: 'displaystyle="true" scriptlevel="0"',
  textstyle: 'displaystyle="false" scriptlevel="0"',
  scriptstyle: 'displaystyle="false" scriptlevel="1"',
  scriptscriptstyle: 'displaystyle="false" scriptlevel="2"',
};
const STYLE_LEVEL = { displaystyle: 0, textstyle: 0, scriptstyle: 1, scriptscriptstyle: 2 };

const NEGATIVE_SPACE = { '!': -0.1667, negthinspace: -0.1667, negmedspace: -0.2222, negthickspace: -0.2778 };

function styled(ch, font) {
  if (!font || font === 'normal') return ch;
  const cp = ch.codePointAt(0);
  // \boldsymbol makes what is italic bold italic, and what is upright
  // bold: digits, capital Greek and \nabla.
  if (font === 'boldsymbol') {
    const upright = (cp >= 0x30 && cp <= 0x39) || (cp >= 0x391 && cp <= 0x3A9) || cp === 0x3F4 || ch === '∇';
    return styled(ch, upright ? 'bold' : 'bold-italic');
  }
  const latin = ALPHABET[font];
  if (latin) {
    const [cap, small, digit, holes] = latin;
    if (holes[ch]) return String.fromCodePoint(holes[ch]);
    if (cp >= 0x41 && cp <= 0x5A) return String.fromCodePoint(cap + cp - 0x41);
    if (cp >= 0x61 && cp <= 0x7A) return String.fromCodePoint(small + cp - 0x61);
    if (digit && cp >= 0x30 && cp <= 0x39) return String.fromCodePoint(digit + cp - 0x30);
  }
  const greek = GREEK_ALPHABET[font];
  if (greek) {
    if (cp >= 0x391 && cp <= 0x3A9) return String.fromCodePoint(greek[0] + cp - 0x391);
    if (cp === 0x3F4) return String.fromCodePoint(greek[0] + 17);
    if (ch === '∇') return String.fromCodePoint(greek[0] + 25);
    if (cp >= 0x3B1 && cp <= 0x3C9) return String.fromCodePoint(greek[1] + cp - 0x3B1);
    const tail = T.GREEK_SMALL_TAIL.indexOf(ch);
    if (tail >= 0) return String.fromCodePoint(greek[1] + 25 + tail);
  }
  return ch;
}

// Environments: how each lays out its columns and whether it is set as a
// display. Column alignment repeats: aligned is right, left, right, ...
// A numbered one gives each row a number unless the row says \notag; one
// that owns its rows' tags draws \tag at the right of the row, where the
// inner ones (aligned, gathered, split) leave it to what holds them.
const ENV = {
  aligned: { cols: 'rl', display: true, cls: 'tex-align', placed: true },
  align: { cols: 'rl', display: true, cls: 'tex-align', number: true, tags: true },
  'align*': { cols: 'rl', display: true, cls: 'tex-align', tags: true },
  alignat: { cols: 'rl', display: true, cls: 'tex-align', arg: true, number: true, tags: true },
  'alignat*': { cols: 'rl', display: true, cls: 'tex-align', arg: true, tags: true },
  alignedat: { cols: 'rl', display: true, cls: 'tex-align', arg: true, placed: true },
  flalign: { cols: 'rl', display: true, cls: 'tex-align', number: true, tags: true },
  'flalign*': { cols: 'rl', display: true, cls: 'tex-align', tags: true },
  split: { cols: 'rl', display: true, cls: 'tex-align' },
  eqnarray: { cols: 'rcl', display: true, cls: 'tex-align', noRepeat: true, number: true, tags: true },
  'eqnarray*': { cols: 'rcl', display: true, cls: 'tex-align', noRepeat: true, tags: true },
  gathered: { cols: 'c', display: true, cls: 'tex-gather', placed: true },
  gather: { cols: 'c', display: true, cls: 'tex-gather', number: true, tags: true },
  'gather*': { cols: 'c', display: true, cls: 'tex-gather', tags: true },
  equation: { cols: 'c', display: true, cls: 'tex-gather', number: true, tags: true },
  'equation*': { cols: 'c', display: true, cls: 'tex-gather', tags: true },
  multline: { cols: 'c', display: true, cls: 'tex-gather', multline: true, number: true, tags: true },
  'multline*': { cols: 'c', display: true, cls: 'tex-gather', multline: true, tags: true },
  cases: { cols: 'll', display: false, cls: 'tex-cases', open: '{' },
  dcases: { cols: 'll', display: true, cls: 'tex-cases', open: '{' },
  rcases: { cols: 'll', display: false, cls: 'tex-cases', close: '}' },
  drcases: { cols: 'll', display: true, cls: 'tex-cases', close: '}' },
  matrix: { cols: 'c', display: false, cls: 'tex-matrix' },
  smallmatrix: { cols: 'c', display: false, cls: 'tex-matrix tex-small', script: true },
  pmatrix: { cols: 'c', display: false, cls: 'tex-matrix', open: '(', close: ')' },
  bmatrix: { cols: 'c', display: false, cls: 'tex-matrix', open: '[', close: ']' },
  Bmatrix: { cols: 'c', display: false, cls: 'tex-matrix', open: '{', close: '}' },
  vmatrix: { cols: 'c', display: false, cls: 'tex-matrix', open: '|', close: '|' },
  Vmatrix: { cols: 'c', display: false, cls: 'tex-matrix', open: '‖', close: '‖' },
  array: { spec: true, display: false, cls: 'tex-matrix tex-array', placed: true },
  darray: { spec: true, display: true, cls: 'tex-matrix tex-array', placed: true },
  subarray: { spec: true, display: false, cls: 'tex-matrix tex-small', script: true },
};
for (const name of ['matrix', 'pmatrix', 'bmatrix', 'Bmatrix', 'vmatrix', 'Vmatrix']) {
  ENV[`${name}*`] = { ...ENV[name], starred: true };
}
const ALIGN_NAME = { l: 'left', c: 'center', r: 'right' };

const mo = (ch, attrs = '') => `<mo${attrs}>${escapeHtml(ch)}</mo>`;
const mi = (ch, attrs = '') => `<mi${attrs}>${escapeHtml(ch)}</mi>`;
const mrow = (inner) => `<mrow>${inner}</mrow>`;
const ord = (ml) => ({ kind: 'ord', ml });
const unknown = (name) => ord(`<mtext class="tex-unknown">${escapeHtml(name)}</mtext>`);
const fence = (ch, form) => (ch ? mo(ch, ` fence="true" form="${form}" stretchy="true"`) : '');
const EMPTY = '<mrow></mrow>';

// A space, in em. MathML Core has no negative <mspace>, so a negative
// space is an empty row with a negative margin, as Temml draws it.
function space(em) {
  if (em > 0) return `<mspace width="${em}em"></mspace>`;
  if (em < 0) return `<mrow style="margin-left:${em}em"></mrow>`;
  return '';
}

// A colour for \color and its kin: a name Temml knows, a CSS name, or a
// hex triple, nothing an attribute could be broken out of. Or a colour
// given in a model: \color[RGB]{255,0,0}.
const CSS_COLOR = /^[A-Za-z]{1,20}$/;
const HEX = /^#?([0-9A-Fa-f]{6}|[0-9A-Fa-f]{3})$/;
const hex2 = (n) => Math.round(Math.min(255, Math.max(0, n))).toString(16).padStart(2, '0');
function colorFromModel(model, spec) {
  const nums = spec.split(',').map((x) => x.trim());
  const num = (x, max) => {
    if (!/^\d*\.?\d+$/.test(x)) return null;
    const v = parseFloat(x);
    return v >= 0 && v <= max ? v : null;
  };
  const rgb = (r, g, b) => (r === null || g === null || b === null ? null : `#${hex2(r)}${hex2(g)}${hex2(b)}`);
  const unit = (x) => (num(x, 1) === null ? null : num(x, 1) * 255);
  switch (model) {
    case 'RGB': return nums.length === 3 ? rgb(...nums.map((x) => num(x, 255))) : null;
    case 'rgb': return nums.length === 3 ? rgb(...nums.map(unit)) : null;
    case 'HTML': return /^[0-9A-Fa-f]{6}$/.test(spec.trim()) ? `#${spec.trim().toLowerCase()}` : null;
    case 'gray': return nums.length === 1 ? rgb(unit(nums[0]), unit(nums[0]), unit(nums[0])) : null;
    case 'cmyk': {
      if (nums.length !== 4) return null;
      const [c, m, y, k] = nums.map((x) => num(x, 1));
      if ([c, m, y, k].includes(null)) return null;
      return rgb(255 * (1 - c) * (1 - k), 255 * (1 - m) * (1 - k), 255 * (1 - y) * (1 - k));
    }
    default: return null;
  }
}

// A length, in em, or null for one that is unreadable or too large to
// mean anything. negative says whether a negative length is allowed.
const UNIT = {
  em: 1, ex: 0.43, pt: 0.1, px: 0.0625, mu: 1 / 18, mm: 0.2845, cm: 2.845, in: 7.227,
  bp: 0.1004, pc: 1.2, dd: 0.107, cc: 1.284, nd: 0.1067, nc: 1.28, sp: 0.1 / 65536,
};
function length(raw, negative = false) {
  const m = /^\s*([-+]?)\s*(\d*\.?\d+)\s*([a-z]{2})\s*$/.exec(raw);
  if (!m || !has(UNIT, m[3])) return null;
  let em = parseFloat(m[2]) * UNIT[m[3]];
  if (m[1] === '-') em = -em;
  if (Math.abs(em) >= 20 || (em < 0 && !negative)) return null;
  return Math.round(em * 10000) / 10000;
}

// glue joins two pieces of source, with a space between them when the
// first ends in a control word and the second starts with a letter:
// \alpha and b must not become \alphab.
function glue(a, b) {
  if (/^[A-Za-z@]/.test(b) && endsInControlWord(a)) return `${a} ${b}`;
  return a + b;
}

// endsInControlWord looks back over the letters at the end of a, not the
// whole of a: a macro body is glued together once per parameter. It looks
// no further back than a command's name runs, MAX_NAME letters, so a long
// run of letters glued to many times is not read back to its start.
function endsInControlWord(a) {
  let k = a.length;
  const stop = Math.max(0, k - MAX_NAME);
  while (k > stop && /[A-Za-z@]/.test(a[k - 1])) k--;
  return k < a.length && k > 0 && a[k - 1] === '\\';
}

// newTexDocument is what the formulas of one reply share: the macros
// \gdef makes, the equation counter, the labels \ref looks up, and the
// expansion budget.
export function newTexDocument() {
  return { macros: new Map(), eqn: 0, labels: new Map(), work: 0, read: 0, output: 0, unresolved: false };
}

// One operator alone, in rows of nothing else.
const LONE_MO = /^((?:<mrow>)*)<mo((?: [a-z]+="[^"]*")*)>([^<]*)<\/mo>((?:<\/mrow>)*)$/;
// The [spacing] after \\: a length on the same line, a number with a
// unit or a length register (\jot, \baselineskip), with glue after it
// if any: [2pt], [-.5em], [2\jot], [2pt plus 1pt]. No two parts can match
// the same characters, so a long run of digits is read once.
const NUMBER = '[-+]?(?:\\d+(?:\\.\\d*)?|\\.\\d+)';
const REGISTER = '\\\\(?:jot|[a-z]*(?:skip|amount|sep|width|height))';
const LENGTH = `(?:${NUMBER}[ \\t]*(?:pt|pc|in|bp|cm|mm|dd|cc|sp|ex|em|mu|px|${REGISTER})|[-+]?${REGISTER})`;
const GLUE = `(?:[ \\t]+(?:plus|minus)[ \\t]*${NUMBER}[ \\t]*(?:pt|pc|in|bp|cm|mm|dd|cc|sp|ex|em|mu|px|fil{1,3}|${REGISTER}))*`;
const ROW_SPACING = new RegExp(`[ \\t]*\\[[ \\t]*${LENGTH}${GLUE}[ \\t]*\\]`, 'y');

class Parser {
  constructor(src, ctx) {
    ctx.read += src.length;
    ctx.doc.read += src.length;
    if (ctx.read > MAX_READ || ctx.doc.read > MAX_DOC_READ) throw new TexError('a formula that reads too much');
    this.s = src;
    this.i = 0;
    this.depth = 0;
    this.font = null;
    this.level = 0; // how deep in scripts: \mathchoice reads it
    this.ctx = ctx;
  }

  fail(why) { throw new TexError(why); }

  // --- Tokens ---

  skipSpace() {
    while (this.i < this.s.length && /\s/.test(this.s[this.i])) this.i++;
  }

  // readRaw returns the next token and moves past it, or null at the end.
  // Macros are not expanded: that is read's job.
  readRaw() {
    this.skipSpace();
    if (this.i >= this.s.length) return null;
    const start = this.i;
    const c = this.s[this.i];
    if (c === '\\') {
      const word = /\\([A-Za-z@]+)/y;
      word.lastIndex = this.i;
      const m = word.exec(this.s);
      if (m) {
        if (m[1].length > MAX_NAME) this.fail('a command name too long');
        this.i += m[0].length;
        return { t: 'cmd', v: m[1], start };
      }
      if (this.i + 1 >= this.s.length) this.fail('a backslash at the end');
      const sym = String.fromCodePoint(this.s.codePointAt(this.i + 1));
      this.i += 1 + sym.length;
      if (/\s/.test(sym)) return { t: 'cmd', v: ' ', start }; // the control space
      if (/[\u0000-\u001f\u007f]/.test(sym)) this.fail('a control character');
      return { t: 'cmd', v: sym, start };
    }
    if ('{}^_&\''.includes(c)) {
      this.i++;
      return { t: c, start };
    }
    const ch = String.fromCodePoint(this.s.codePointAt(this.i));
    this.i += ch.length;
    // A control character is a placeholder js/markdown.js put there, or
    // something no formula contains.
    if (/[\u0000-\u001f\u007f]/.test(ch)) this.fail('a control character');
    return { t: 'ch', v: ch, start };
  }

  // read returns the next token with macros expanded.
  read() {
    for (;;) {
      const t = this.readRaw();
      if (!t || t.t !== 'cmd') return t;
      const def = this.macro(t.v);
      if (!def) return t;
      this.expand(t.start, def);
    }
  }

  // peek returns the next token without moving past it. A macro it meets
  // is expanded in place, which is what reading it would do anyway.
  peek() {
    const at = this.i;
    const t = this.read();
    this.i = t ? t.start : at;
    return t;
  }

  isCmd(t, ...names) { return Boolean(t) && t.t === 'cmd' && names.includes(t.v); }

  expect(type) {
    const t = this.read();
    if (!t || t.t !== type) this.fail(`expected ${type}`);
  }

  // raw reads a braced argument as source text: \text{...}, \begin{...},
  // a colour, a length. Braces inside it balance; \{ and \} do not count.
  raw() {
    this.skipSpace();
    if (this.s[this.i] !== '{') {
      // One token: \text x, \hspace1em is not TeX, but \kern1em is.
      const t = this.readRaw();
      if (!t || t.t === '}') this.fail('a missing argument');
      return this.s.slice(t.start, this.i);
    }
    const close = matchBrace(this.s, this.i);
    if (close < 0) this.fail('an unclosed brace');
    const text = this.s.slice(this.i + 1, close);
    this.i = close + 1;
    return text;
  }

  // An optional [argument], as source text, or null.
  optional() {
    this.skipSpace();
    if (this.s[this.i] !== '[') return null;
    let depth = 0;
    const start = this.i + 1;
    for (; this.i < this.s.length; this.i++) {
      const c = this.s[this.i];
      if (c === '\\') { this.i++; continue; }
      if (c === '{') depth++;
      else if (c === '}') depth--;
      else if (c === ']' && depth === 0) {
        this.i++;
        return this.s.slice(start, this.i - 1);
      }
    }
    this.fail('an unclosed [');
    return null;
  }

  // nextIs says whether the next character, after spaces, is c.
  nextIs(c) {
    let j = this.i;
    while (j < this.s.length && /\s/.test(this.s[j])) j++;
    return this.s[j] === c;
  }

  // sub parses source text on its own, at this depth, in this font and at
  // this script level.
  sub(src) {
    const p = new Parser(src, this.ctx);
    p.depth = this.depth;
    p.font = this.font;
    p.level = this.level;
    const items = p.list(() => false);
    if (p.peek()) p.fail('a stray token');
    return items;
  }

  // --- Macros ---

  // macro is the definition of a name, or null for a name that is not a
  // macro: the formula's own definitions first, then the reply's, then
  // the ones built in.
  macro(name) {
    const c = this.ctx;
    if (c.local.has(name)) return c.local.get(name);
    if (c.pending.has(name)) return c.pending.get(name);
    if (c.doc.macros.has(name)) return c.doc.macros.get(name);
    if (has(MACROS, name)) return { params: MACROS[name][0], body: MACROS[name][1] };
    if (has(PRIMITIVES, name)) return { fn: PRIMITIVES[name] };
    return null;
  }

  // expand replaces a macro, from start to the end of its arguments, with
  // what it stands for, and leaves the position at the start of that.
  expand(start, def) {
    if (++this.ctx.expansions > MAX_EXPANSIONS) this.fail('too many macro expansions');
    const text = def.fn ? def.fn(this) : this.substitute(def.body, this.macroArgs(def));
    this.splice(start, this.i, text);
  }

  splice(start, end, text) {
    const s = glue(this.s.slice(0, start) + text, this.s.slice(end));
    if (s.length > MAX_EXPANDED) this.fail('a macro expansion too long');
    this.charge(s.length);
    const grown = Math.max(0, s.length - this.s.length);
    this.ctx.read += grown;
    this.ctx.doc.read += grown;
    if (this.ctx.read > MAX_READ || this.ctx.doc.read > MAX_DOC_READ) this.fail('a formula that reads too much');
    this.s = s;
    this.i = start;
  }

  // charge counts n characters of copying against the formula's bound and
  // the reply's.
  charge(n) {
    const c = this.ctx;
    c.work += n;
    c.doc.work += n;
    if (c.work > MAX_FORMULA_WORK || c.doc.work > MAX_DOC_WORK) this.fail('too much macro expansion');
  }

  // macroArg reads one undelimited argument: a {group} without its braces,
  // or one token.
  macroArg() {
    this.skipSpace();
    if (this.i >= this.s.length) this.fail('a missing argument');
    if (this.s[this.i] === '{') return this.raw();
    const t = this.readRaw();
    if (!t || t.t === '}') this.fail('a missing argument');
    return this.s.slice(t.start, this.i);
  }

  // delimitedArg reads an argument that runs to the delimiter: what
  // \def\foo#1.{...} reads for #1.
  delimitedArg(delim) {
    let depth = 0;
    const start = this.i;
    for (let j = this.i; j < this.s.length; j++) {
      const c = this.s[j];
      if (c === '\\' && !(depth === 0 && this.s.startsWith(delim, j))) { j++; continue; }
      if (depth === 0 && this.s.startsWith(delim, j)) {
        this.i = j + delim.length;
        let arg = this.s.slice(start, j);
        if (arg.startsWith('{') && matchBrace(arg, 0) === arg.length - 1) arg = arg.slice(1, -1);
        return arg;
      }
      if (c === '{') depth++;
      else if (c === '}' && --depth < 0) break;
    }
    this.fail('a macro argument without its delimiter');
    return '';
  }

  macroArgs(def) {
    const args = [];
    let k = 0;
    if (def.prefix) {
      if (!this.s.startsWith(def.prefix, this.i)) this.fail('a macro used without its delimiter');
      this.i += def.prefix.length;
    }
    if (def.opt !== undefined && def.params > 0) {
      const o = this.optional();
      args.push(o === null ? def.opt : o);
      k = 1;
    }
    for (; k < def.params; k++) {
      const delim = def.delims && def.delims[k];
      args.push(delim ? this.delimitedArg(delim) : this.macroArg());
    }
    return args;
  }

  substitute(body, args) {
    let out = '';
    let run = '';
    for (let j = 0; j < body.length; j++) {
      const c = body[j];
      if (c !== '#') { run += c; continue; }
      const n = body[j + 1];
      if (n === '#') { run += '#'; j++; continue; }
      if (!/^[1-9]$/.test(n || '') || args[+n - 1] === undefined) this.fail('a parameter the macro does not have');
      out = glue(glue(out, run), args[+n - 1]);
      run = '';
      j++;
      // A body that repeats its argument is as long as the copies: stop
      // at the bound, before making the rest of them.
      if (out.length > MAX_EXPANDED) this.fail('a macro expansion too long');
    }
    return glue(out, run);
  }

  // builtIn says whether the parser draws \name itself, for
  // \providecommand. It draws the name alone in a formula of its own, in
  // a reply of its own, so nothing the command does (\notag, \label) is
  // left behind and nothing the reply defined is copied; a command that
  // wants an argument fails there, and is built in too. The answer is
  // kept: a macro may ask about one name thousands of times.
  builtIn(name) {
    if (name.length > MAX_NAME) return false;
    let known = BUILT_IN.get(name);
    if (known === undefined) {
      try {
        known = !join(new Parser(`\\${name}`, newContext(newTexDocument(), false)).list(() => false)).includes('tex-unknown');
      } catch {
        known = true;
      }
      if (BUILT_IN.size >= 1000) BUILT_IN.clear();
      BUILT_IN.set(name, known);
    }
    return known;
  }

  // define makes name mean def, in the formula or, for \gdef and
  // \global, in the reply. Nothing reaches the reply unless the formula
  // is drawn. A local definition is undone at the end
  // of the group it is made in, as TeX's save stack undoes it: the group
  // notes what the name meant before, once. A global one holds at every
  // level, so it replaces the local meaning and no group undoes it.
  define(name, def, global) {
    const c = this.ctx;
    if (global) {
      c.pending.set(name, def);
      c.local.delete(name);
      for (const saved of c.saves) saved.delete(name);
      return;
    }
    const saved = c.saves[c.saves.length - 1];
    if (saved && !saved.has(name)) saved.set(name, c.local.get(name));
    c.local.set(name, def);
  }

  // inGroup runs read inside a group: {...}, or an environment.
  inGroup(read) {
    const c = this.ctx;
    c.saves.push(new Map());
    try {
      return read();
    } finally {
      for (const [name, def] of c.saves.pop()) {
        if (def === undefined) c.local.delete(name);
        else c.local.set(name, def);
      }
    }
  }

  // \def\name<parameters>{body}, and \gdef, \edef, \xdef.
  def(kind, global) {
    const t = this.readRaw();
    if (!t || t.t !== 'cmd') this.fail('\\def without a name');
    const start = this.i;
    while (this.i < this.s.length && this.s[this.i] !== '{') {
      if (this.s[this.i] === '}') this.fail('\\def without a body');
      if (this.s[this.i] === '\\') this.i++;
      this.i++;
    }
    const parts = this.s.slice(start, this.i).split(/#([1-9])/);
    // parts: what comes before #1, then "1" and what comes after it, ...
    const def = { params: 0, delims: [] };
    if (parts[0].trim()) def.prefix = parts[0].trim();
    for (let k = 1; k < parts.length; k += 2) {
      if (+parts[k] !== def.params + 1) this.fail('macro parameters out of order');
      def.params++;
      def.delims.push(parts[k + 1].trim());
    }
    let body = this.raw();
    if (kind === 'edef' || kind === 'xdef') body = this.expandAll(body);
    def.body = body;
    this.define(t.v, def, global || kind === 'gdef' || kind === 'xdef');
  }

  // \newcommand{\name}[n][default]{body}, \renewcommand, \providecommand.
  newcommand(kind) {
    if (this.s[this.i] === '*') this.i++;
    this.skipSpace();
    let name;
    if (this.s[this.i] === '{') {
      const m = /^\s*\\([A-Za-z@]+|[^A-Za-z@\s])\s*$/.exec(this.raw());
      if (!m) this.fail(`\\${kind} without a name`);
      name = m[1];
    } else {
      const t = this.readRaw();
      if (!t || t.t !== 'cmd') this.fail(`\\${kind} without a name`);
      name = t.v;
    }
    const n = this.optional();
    let params = 0;
    if (n !== null) {
      if (!/^\s*[0-9]\s*$/.test(n)) this.fail('a number of arguments that is not one digit');
      params = parseInt(n, 10);
    }
    const opt = this.optional();
    const body = this.raw();
    if (kind === 'providecommand' && (this.macro(name) || this.builtIn(name))) return;
    const def = { params, body };
    if (opt !== null) def.opt = opt;
    this.define(name, def, false);
  }

  // \let\a=\b, and \futurelet\a\b\c, which is \let\a=\c before \b\c.
  let(global, future) {
    const a = this.readRaw();
    if (!a || a.t !== 'cmd') this.fail('\\let without a name');
    this.skipSpace();
    if (!future && this.s[this.i] === '=') {
      this.i++;
      if (this.s[this.i] === ' ') this.i++;
    }
    let b = this.readRaw();
    let resume = null;
    if (future && b) {
      resume = b.start;
      b = this.readRaw();
    }
    if (!b) this.fail('\\let without a value');
    const text = this.s.slice(b.start, this.i);
    let def;
    if (b.t === 'cmd') {
      const d = this.macro(b.v);
      if (d) def = d;
      else if (b.v === a.v) def = null; // \let\frac\frac
      else def = { params: 0, body: text };
    } else {
      def = { params: 0, body: text };
    }
    if (def) this.define(a.v, def, global);
    if (resume !== null) this.i = resume;
  }

  // expandAll expands every macro in text, for \edef.
  expandAll(text) {
    const p = new Parser(text, this.ctx);
    let out = '';
    while (p.i < p.s.length) {
      if (p.s[p.i] !== '\\') {
        out += p.s[p.i];
        p.i++;
        continue;
      }
      const start = p.i;
      const t = p.readRaw();
      if (t.v === 'noexpand') {
        const n = p.readRaw();
        if (n) out = glue(out, p.s.slice(n.start, p.i));
        continue;
      }
      const def = p.macro(t.v);
      if (def && !def.fn) {
        p.expand(start, def);
        continue;
      }
      out = glue(out, p.s.slice(start, p.i));
    }
    return out;
  }

  // --- Lists ---

  // list reads atoms until stop(token) or the end, and returns them.
  // With one \over already in the group, a second is refused, as TeX
  // refuses it: a \over b \over c is ambiguous.
  list(stop, oneInfix = false) {
    const items = [];
    for (;;) {
      const t = this.peek();
      if (!t || stop(t)) break;
      if (t.t === '}') this.fail('an unexpected }');
      if (t.t === '&') this.fail('a misplaced &');
      if (t.t === 'cmd' && this.switch(t.v, items, stop, oneInfix)) break;
      if (t.t === 'cmd' && INFIX.has(t.v)) {
        if (oneInfix) this.fail(`a second \\${t.v} in one group`);
        this.read();
        return [this.infix(t.v, items, stop)];
      }
      const node = this.scripted();
      if (!node) continue;
      // 10{,}000 is one number: TeX's way of writing a comma that is not
      // punctuation.
      const n = items.length;
      if (node.kind === 'mn' && n >= 2 && items[n - 1].kind === 'sep' && items[n - 2].kind === 'mn') {
        const sep = items.pop();
        const num = items.pop();
        items.push(number(num.text + sep.text + node.text));
        continue;
      }
      items.push(node);
    }
    return items;
  }

  // switch handles a command that applies to the rest of the list: a
  // style, a size, an old-style font, a colour. It reads the rest of the
  // list into items and says whether it did.
  switch(v, items, stop, oneInfix) {
    // What a switch applies to is the rest of the group, drawn inside it:
    // a level of nesting, counted as one.
    const rest = () => this.nested(() => this.list(stop, oneInfix));
    if (has(STYLE, v)) {
      this.read();
      const was = this.level;
      this.level = STYLE_LEVEL[v];
      try {
        items.push(ord(`<mstyle ${STYLE[v]}>${join(rest())}</mstyle>`));
      } finally {
        this.level = was;
      }
      return true;
    }
    if (has(T.SIZES, v)) {
      this.read();
      items.push(ord(`<mstyle mathsize="${T.SIZES[v]}">${join(rest())}</mstyle>`));
      return true;
    }
    if (has(T.FONT_SWITCH, v)) {
      this.read();
      const was = this.font;
      this.font = T.FONT_SWITCH[v];
      try {
        items.push(...rest());
      } finally {
        this.font = was;
      }
      return true;
    }
    if (v === 'color') {
      this.read();
      const color = this.color();
      const inner = join(rest());
      items.push(ord(color ? `<mstyle mathcolor="${color}">${inner}</mstyle>` : mrow(inner)));
      return true;
    }
    return false;
  }

  // infix draws {a \over b} and its kin: what came before it in the
  // group over what comes after.
  infix(name, before, stop) {
    let thick = '';
    if (name === 'above') {
      this.skipSpace();
      const em = length(this.rawLength(this.s[this.i] === '{'));
      if (em === null) this.fail('\\above without a length');
      thick = ` linethickness="${em}em"`;
    }
    if (name === 'atop' || name === 'choose' || name === 'brace' || name === 'brack') thick = ' linethickness="0"';
    const after = this.nested(() => this.list(stop, true));
    let ml = `<mfrac${thick}>${mrow(join(before))}${mrow(join(after))}</mfrac>`;
    const fences = { choose: ['(', ')'], brace: ['{', '}'], brack: ['[', ']'] }[name];
    if (fences) ml = mrow(fence(fences[0], 'prefix') + ml + fence(fences[1], 'postfix'));
    return ord(ml);
  }

  // rows reads a table: cells split at &, rows at \\, until stop(token)
  // or the end. A final \\ makes no empty row. A rule above a row
  // (\hline, \hdashline) is kept in rows.lines, by row. With tags set,
  // the row keeps the \tag, \notag and \label written in it.
  rows(stop, tags = false) {
    const ctx = this.ctx;
    const saved = [ctx.rowTag, ctx.rowLabels];
    const rows = [];
    rows.lines = [];
    let row = [];
    const begin = () => {
      if (tags) {
        ctx.rowTag = undefined;
        ctx.rowLabels = [];
      }
      for (;;) {
        const t = this.peek();
        if (!this.isCmd(t, 'hline', 'hdashline')) break;
        this.read();
        rows.lines[rows.length] = t.v === 'hline' ? 'solid' : 'dashed';
      }
    };
    const end = () => {
      if (tags) {
        row.tag = ctx.rowTag;
        row.labels = ctx.rowLabels;
      }
      rows.push(row);
      row = [];
    };
    try {
      begin();
      for (;;) {
        row.push(this.list((t) => t.t === '&' || this.isCmd(t, '\\', 'cr', 'newline') || stop(t)));
        const t = this.peek();
        if (t && t.t === '&') {
          this.read();
          continue;
        }
        if (t && this.isCmd(t, '\\', 'cr', 'newline')) {
          this.read();
          if (t.v === '\\') {
            // \\* only forbids a page break there; \\[2pt] is spacing.
            // Neither is drawn.
            if (this.s[this.i] === '*') this.i++;
            // Its [spacing] is a length on the same line, \\[2pt] or
            // \\ [6pt]. A bracket that holds no length, or is on the next
            // line, starts the next row: [L_x, L_y] = 0.
            ROW_SPACING.lastIndex = this.i;
            if (ROW_SPACING.test(this.s)) this.i = ROW_SPACING.lastIndex;
          }
          end();
          begin();
          continue;
        }
        end();
        break;
      }
    } finally {
      if (tags) [ctx.rowTag, ctx.rowLabels] = saved;
    }
    // After a final \\, the empty row is not one; a rule there is the rule
    // under the last row.
    const last = rows[rows.length - 1];
    if (rows.length > 1 && last.length === 1 && last[0].length === 0 && !last.tag) rows.pop();
    return rows;
  }

  // --- Atoms ---

  // scripted reads one atom with its ^, _ and primes.
  scripted() {
    const t = this.peek();
    let base;
    if (t.t === '^' || t.t === '_' || t.t === '\'') base = ord(EMPTY);
    else base = this.atom();
    let sub = null;
    let sup = null;
    const primes = [];
    for (;;) {
      const s = this.peek();
      if (!s) break;
      if (s.t === '\'') {
        this.read();
        primes.push(mo('′'));
        continue;
      }
      if (s.t === '^' || s.t === '_') {
        this.read();
        if (s.t === '^' ? sup : sub) this.fail(`a double ${s.t === '^' ? 'super' : 'sub'}script`);
        this.level++;
        let a;
        try {
          a = this.arg();
        } finally {
          this.level--;
        }
        if (s.t === '^') sup = a;
        else sub = a;
        continue;
      }
      if (this.isCmd(s, 'limits', 'nolimits', 'displaylimits')) {
        this.read();
        if (base && (base.kind === 'bigop' || base.kind === 'int' || base.kind === 'limop')) base.limits = s.v === 'nolimits' ? false : s.v === 'limits' ? true : null;
        continue;
      }
      break;
    }
    if (!base) {
      if (!sub && !sup && !primes.length) return null;
      base = ord(EMPTY);
    }
    if (primes.length) sup = ord(mrow(primes.join('') + (sup ? sup.ml : '')));
    if (!sub && !sup) return base;
    const b = build(base) || EMPTY;
    if (base.kind === 'brace') {
      // A brace takes the script on its own side as its label, under
      // \underbrace and over \overbrace, and the other as a script.
      const [tag, label, other] = base.under ? ['munder', sub, sup] : ['mover', sup, sub];
      let ml = label ? `<${tag}>${b}${label.ml}</${tag}>` : b;
      if (other) ml = base.under ? `<msup>${ml}${other.ml}</msup>` : `<msub>${ml}${other.ml}</msub>`;
      return ord(ml);
    }
    // Limits go under and over: a big operator, unless \nolimits; an
    // integral only with \limits. The browser moves them beside the
    // operator inline (movablelimits). It moves an operator, not a word:
    // \operatorname*{argmax} and \mathop{...} have theirs under only in
    // a display, where TeX puts them.
    const word = base.kind === 'limop' && base.word !== undefined;
    const under = (base.kind === 'bigop' && base.limits !== false) || (base.kind === 'int' && base.limits === true)
      || (base.kind === 'limop' && !word && base.limits !== false)
      || (word && (base.limits === true || (base.limits === null && this.ctx.display && this.level === 0)));
    const [s1, s2, s3] = under ? ['munder', 'mover', 'munderover'] : ['msub', 'msup', 'msubsup'];
    let ml;
    if (sub && sup) ml = `<${s3}>${b}${sub.ml}${sup.ml}</${s3}>`;
    else if (sub) ml = `<${s1}>${b}${sub.ml}</${s1}>`;
    else ml = `<${s2}>${b}${sup.ml}</${s2}>`;
    // A function keeps its spacing with its scripts on: \sin^2 x. A big
    // operator is still one for a sign after it: \sum_i -a_i.
    const kind = base.kind === 'fn' || base.kind === 'limop' ? 'fn' : base.kind === 'op' ? 'op' : 'ord';
    return { kind, ml, operator: base.kind === 'bigop' || base.kind === 'int' };
  }

  // arg reads one argument: a {group}, or a single token. A digit run is
  // one digit here: x^23 is x squared, then 3.
  arg() {
    const t = this.peek();
    if (!t || t.t === '}' || t.t === '&' || t.t === '^' || t.t === '_') this.fail('a missing argument');
    let node;
    if (t.t === 'ch') {
      this.read();
      node = this.char(t.v, true);
    } else {
      node = this.atom();
    }
    if (!node) return ord(EMPTY);
    // An argument that draws nothing (\hspace{0em}) is still one child of
    // the \frac or script it is an argument of. It keeps what it was made
    // from, so a script after it still finds an operator or a brace:
    // \mathrm\int_0^1, \mathbf\sum\limits_i, \mathbf\underbrace{x}_n.
    return { ...node, ml: build(node) || EMPTY };
  }

  // group reads a {group}. A group of one comma or period is the separator
  // of a number.
  group() {
    this.expect('{');
    const start = this.i;
    const items = this.inGroup(() => this.list((t) => t.t === '}'));
    this.expect('}');
    const src = this.s.slice(start, this.i - 1).trim();
    if (src === ',' || src === '.') return { kind: 'sep', text: src, ml: mo(src, ' lspace="0em" rspace="0em"') };
    // What a group of one holds: {=} under \overset is still a relation.
    return { kind: 'ord', inner: items.length === 1 ? items[0].kind : 'ord', ml: mrow(join(items)) };
  }

  // nested reads one level deeper, within the bound on nesting.
  nested(read) {
    if (++this.depth > MAX_DEPTH) this.fail('nesting too deep');
    try {
      return read();
    } finally {
      this.depth--;
    }
  }

  atom() {
    if (++this.depth > MAX_DEPTH) this.fail('nesting too deep');
    try {
      const t = this.peek();
      if (!t) this.fail('the formula ends where something was expected');
      if (t.t === '{') return this.group();
      this.read();
      if (t.t === 'ch') return this.char(t.v);
      if (t.t === 'cmd') return this.command(t.v);
      this.fail(`an unexpected ${t.t}`);
      return null;
    } finally {
      this.depth--;
    }
  }

  // char draws one character of the source, and the run of digits or
  // upright letters it starts, unless one is set: x^23, \mathrm dx.
  char(c, one = false) {
    if (/[0-9]/.test(c) || (c === '.' && /[0-9]/.test(this.s[this.i] || ''))) {
      let text = c;
      if (!one) {
        const run = /[0-9]*(?:\.[0-9]+)?/y;
        run.lastIndex = this.i;
        const m = run.exec(this.s);
        if (m && m[0]) {
          text += m[0];
          this.i += m[0].length;
        }
      }
      return number([...text].map((d) => styled(d, this.font)).join(''));
    }
    if (/[A-Za-z]/.test(c)) {
      if (this.font === 'normal' && !one) {
        // \mathrm{max}: one upright word, not three letters.
        const run = /[A-Za-z]*/y;
        run.lastIndex = this.i;
        const m = run.exec(this.s);
        const word = c + m[0];
        this.i += m[0].length;
        return ord(mi(word, word.length === 1 ? ' mathvariant="normal"' : ''));
      }
      if (this.font === 'normal') return ord(mi(c, ' mathvariant="normal"'));
      return ord(mi(styled(c, this.font)));
    }
    switch (c) {
      case '-': return { kind: 'op', ml: mo('−') };
      case '*': return { kind: 'op', ml: mo('∗') };
      case '~': return ord('<mtext>\u00a0</mtext>');
      case '/': return ord(mo('/', ' lspace="0em" rspace="0em"'));
      case '.': return ord(mo('.', ' lspace="0em" rspace="0em"'));
      case '|': return ord(mo('|', ' stretchy="false"'));
      case '@': case '"': return ord(mi(c));
      // Closing punctuation and a percentage: a sign after them is
      // binary, n! - 1, 50% + 50%.
      case '!': case '?': return { kind: 'close', ml: mo(c) };
      case '%': return ord(mo(c));
      case ':':
        // x := y: the colon and the equals sign are one relation, with no
        // space between them.
        if (!one && this.s[this.i] === '=') {
          this.i++;
          return { kind: 'op', ml: mrow(mo(':', ' lspace="0.2222em" rspace="0em"') + mo('=', ' lspace="0em"')) };
        }
        break;
      default:
    }
    if (OPENING.has(c)) return { kind: 'open', ml: mo(c, ' stretchy="false"') };
    if (CLOSING.has(c)) return { kind: 'close', ml: mo(c, ' stretchy="false"') };
    if (BIGOP_CHARS.has(c)) return { kind: 'bigop', ch: c, limits: null };
    if (INTOP_CHARS.has(c)) return { kind: 'int', ch: c, limits: null };
    // A symbol typed as itself is drawn as its command is: ∞ as \infty,
    // ∂ as \partial, Δ as \Delta.
    if (c >= '\u0391' && c <= '\u03A9') {
      const ch = this.font && this.font !== 'normal' ? styled(c, this.font) : c;
      return ord(mi(ch, ch === c ? ' mathvariant="normal"' : ''));
    }
    if (c === '∇') {
      const ch = styled(c, this.font);
      return ord(mi(ch, ch === c ? ' mathvariant="normal"' : ''));
    }
    if (ORD_CHARS.has(c)) return ord(mi(styled(c, this.font)));
    if (/[\p{L}]/u.test(c)) return ord(mi(styled(c, this.font)));
    if (/[\p{N}]/u.test(c)) return number(c);
    return { kind: 'op', ml: mo(c) };
  }

  // dotsCentred says whether \dots is \cdots where it stands, as amsmath
  // decides: before a binary operator, a relation or a big operator,
  // x_1 + \dots + x_n. Before anything else it is low: a_1, \dots, a_n.
  dotsCentred() {
    const next = /\s*(\\[A-Za-z]+|\S)/y;
    next.lastIndex = this.i;
    const m = next.exec(this.s);
    if (!m) return false;
    const t = m[1];
    if (t[0] !== '\\') return '+-=<>*:'.includes(t);
    const name = t.slice(1);
    return name === 'not' || (has(OP, name) && !/^[,;.!?:]$/.test(OP[name])) || has(BIGOP, name) || has(INTOP, name) || has(XARROW, name);
  }

  command(name) {
    if (has(GREEK, name)) return ord(mi(styled(GREEK[name], this.font)));
    if (has(GREEK_UPPER, name)) {
      const ch = this.font && this.font !== 'normal' ? styled(GREEK_UPPER[name], this.font) : GREEK_UPPER[name];
      return ord(mi(ch, ch === GREEK_UPPER[name] ? ' mathvariant="normal"' : ''));
    }
    if (has(T.UPGREEK, name)) return ord(mi(T.UPGREEK[name], ' mathvariant="normal"'));
    // In a bold font, \nabla and \partial have bold letters of their own.
    if (name === 'dots' && this.dotsCentred()) return ord(mi(styled('⋯', this.font)));
    if (has(ORD, name)) return ord(mi(styled(ORD[name], this.font)));
    if (has(T.ORD_UPRIGHT, name)) {
      const c = styled(T.ORD_UPRIGHT[name], this.font);
      return ord(mi(c, c === T.ORD_UPRIGHT[name] ? ' mathvariant="normal"' : ''));
    }
    if (has(OP, name)) return { kind: 'op', ml: mo(OP[name]) };
    if (has(T.COLONS, name)) return { kind: 'op', ml: mo(T.COLONS[name], ' lspace="0.2778em" rspace="0.2778em"') };
    if (has(BIGOP, name)) return { kind: 'bigop', ch: BIGOP[name], limits: null };
    if (has(INTOP, name)) return { kind: 'int', ch: INTOP[name], limits: null };
    if (FUNCS.has(name)) return { kind: 'fn', ml: mi(name) };
    if (has(LIMFUNCS, name)) return { kind: 'limop', text: LIMFUNCS[name], limits: null };
    if (has(DELIM, '\\' + name)) {
      const ch = DELIM['\\' + name];
      return { kind: OPENING.has(ch) ? 'open' : CLOSING.has(ch) ? 'close' : 'ord', ml: mo(ch, ' stretchy="false"') };
    }
    if (has(T.SPACE, name)) return ord(space(T.SPACE[name]));
    if (has(NEGATIVE_SPACE, name)) return ord(space(NEGATIVE_SPACE[name]));
    if (has(FONT, name)) return this.font_(FONT[name]);
    if (has(T.TEXT, name)) return ord(this.text(this.raw(), T.TEXT[name]));
    if (has(OVER, name)) return this.accent(OVER[name], 'mover');
    if (has(UNDER, name)) return this.accent(UNDER[name], 'munder');
    if (has(T.BRACES, name)) return this.brace(T.BRACES[name]);
    if (has(XARROW, name)) return this.xarrow(XARROW[name]);
    if (has(BIG, name)) return this.big(name);
    if (has(T.MATHCLASS, name)) return this.mathclass(T.MATHCLASS[name], name === 'mathord');
    if (has(BOLD_OP, name)) return { kind: 'op', ml: mo(BOLD_OP[name], ' class="tex-bold" lspace="0.2222em" rspace="0.2222em"') };
    switch (name) {
      case '%': case '#': case '$': case '_': return ord(mi(name));
      case '&': return { kind: 'op', ml: mo('&') };
      case 'colon': return { kind: 'op', ml: mo(':', ' lspace="0em" rspace="0.2778em"') };
      case 'ldotp': return { kind: 'op', ml: mo('.', ' lspace="0em" rspace="0.1667em"') };
      case 'smallint': return { kind: 'op', ml: mo('∫', ' largeop="false" lspace="0em" rspace="0.1667em"') };
      case 'lq': return ord(mo('‘', ' lspace="0em" rspace="0em"'));
      case 'rq': return ord(`<msup>${EMPTY}${mo('′', ' lspace="0em" rspace="0em"')}</msup>`);
      case 'textcircled': {
        const inner = this.raw();
        const ch = [...inner].length === 1 ? circled(inner) : null;
        return ord(ch ? `<mtext>${ch}</mtext>` : `<mrow class="tex-circled">${this.text(inner, '')}</mrow>`);
      }
      case 'grad': case 'gradient': return ord(mi('𝛁'));
      case 'curl': case 'divergence': {
        const op = name === 'curl' ? '×' : '⋅';
        return ord(mrow(mi('𝛁') + mo(op, ' class="tex-bold" lspace="0.2222em" rspace="0.2222em"')));
      }
      case 'frac': case 'dfrac': case 'tfrac': case 'cfrac': {
        if (name === 'cfrac') this.optional();
        const num = this.arg();
        const den = this.arg();
        const frac = `<mfrac>${num.ml}${den.ml}</mfrac>`;
        if (name === 'frac') return ord(frac);
        return ord(`<mstyle displaystyle="${name === 'tfrac' ? 'false' : 'true'}" scriptlevel="0">${frac}</mstyle>`);
      }
      case 'genfrac': return this.genfrac();
      case 'sfrac': {
        const num = this.arg();
        const den = this.arg();
        return ord(mrow(`<msup>${EMPTY}${num.ml}</msup>${mo('⁄', ' lspace="0em" rspace="0em"')}<msub>${EMPTY}${den.ml}</msub>`));
      }
      case 'binom': case 'dbinom': case 'tbinom': {
        const n = this.arg();
        const k = this.arg();
        const b = mrow(`${mo('(')}<mfrac linethickness="0">${n.ml}${k.ml}</mfrac>${mo(')')}`);
        if (name === 'binom') return ord(b);
        return ord(`<mstyle displaystyle="${name === 'tbinom' ? 'false' : 'true'}" scriptlevel="0">${b}</mstyle>`);
      }
      case 'sqrt': {
        const index = this.optional();
        const body = this.arg();
        if (index === null) return ord(`<msqrt>${body.ml}</msqrt>`);
        return ord(`<mroot>${body.ml}${mrow(join(this.sub(index)))}</mroot>`);
      }
      case 'left': return this.leftRight();
      case 'right': case 'middle': this.fail(`\\${name} without \\left`); break;
      case 'begin': return this.environment();
      case 'end': this.fail('\\end without \\begin'); break;
      case '\\': case 'cr': case 'newline': this.fail('a misplaced \\\\'); break;
      case 'operatorname': case 'mathop': {
        const star = this.s[this.i] === '*';
        if (star) this.i++;
        const was = this.font;
        this.font = 'normal';
        let ml;
        try {
          ml = this.arg().ml;
        } finally {
          this.font = was;
        }
        if (star || name === 'mathop') {
          // A word of letters is set as \lim is, an operator whose limits
          // the browser puts under in a display and beside elsewhere.
          const text = plainWord(ml);
          return text === null ? { kind: 'limop', word: ml, limits: null } : { kind: 'limop', text, limits: null };
        }
        return { kind: 'fn', ml };
      }
      case 'not': {
        const t = this.read();
        if (!t) this.fail('\\not at the end');
        if (has(T.NOT, t.v)) return { kind: 'op', ml: mo(T.NOT[t.v]) };
        if (t.t === 'cmd' && has(OP, t.v)) return { kind: 'op', ml: mo(OP[t.v] + '\u0338') };
        if (t.t === 'ch' && /\p{L}/u.test(t.v)) return ord(mi(t.v + '\u0338'));
        if (t.t === 'ch') return { kind: 'op', ml: mo(t.v + '\u0338') };
        this.fail('\\not before something that is not a relation');
        break;
      }
      case 'boxed': return ord(`<mrow class="tex-boxed">${this.arg().ml}</mrow>`);
      case 'fbox': return ord(`<mrow class="tex-boxed">${this.text(this.raw(), '')}</mrow>`);
      case 'colorbox': {
        const color = this.color();
        const body = this.text(this.raw(), '');
        return ord(`<mrow class="tex-colorbox"${color ? ` mathbackground="${color}"` : ''}>${body}</mrow>`);
      }
      case 'fcolorbox': {
        const frame = this.color();
        const color = this.color();
        const body = this.text(this.raw(), '');
        const bg = color ? ` mathbackground="${color}"` : '';
        const border = frame ? ` style="border-color:${frame}"` : '';
        return ord(`<mrow class="tex-colorbox tex-boxed"${bg}${border}>${body}</mrow>`);
      }
      case 'overline': return ord(`<mrow class="tex-overline">${this.arg().ml}</mrow>`);
      case 'underline': return ord(`<mrow class="tex-underline">${this.arg().ml}</mrow>`);
      // \underbar underlines text: \underbar{X} is an upright X.
      case 'underbar': return ord(`<mrow class="tex-underline">${this.text(this.raw(), '')}</mrow>`);
      case 'cancel': case 'bcancel': case 'xcancel': case 'phase': case 'angl': case 'longdiv':
        return ord(`<mrow class="tex-${name}">${this.arg().ml}</mrow>`);
      case 'cancelto': {
        const to = this.arg();
        const body = this.arg();
        return ord(`<msup><mrow class="tex-cancelto">${body.ml}</mrow>${to.ml}</msup>`);
      }
      case 'overset': case 'stackrel': case 'underset': {
        const label = this.arg();
        const base = this.arg();
        const tag = name === 'underset' ? 'munder' : 'mover';
        const rel = base.kind === 'op' || base.inner === 'op';
        // amsmath sets the label with \limits: under an operator such as
        // \sum or \operatorname*{argmax} it stays under, in a line too.
        const ml = rel ? base.ml : base.ml.replace(LONE_MO, (_, open, attrs, ch, close) => `${open}<mo${attrs.replace(/ movablelimits="[^"]*"/, '')} movablelimits="false">${ch}</mo>${close}`);
        return { kind: rel ? 'op' : 'ord', ml: `<${tag}>${ml}${label.ml}</${tag}>` };
      }
      case 'textcolor': {
        const color = this.color();
        const body = this.arg();
        return ord(color ? `<mstyle mathcolor="${color}">${body.ml}</mstyle>` : body.ml);
      }
      case 'definecolor': {
        const cname = this.raw().trim();
        const model = this.raw().trim();
        const c = colorFromModel(model, this.raw());
        if (!/^[A-Za-z][A-Za-z0-9]{0,30}$/.test(cname) || !c) this.fail('a colour that cannot be read');
        this.ctx.colors.set(cname, c);
        return null;
      }
      case 'rule': {
        const raise = this.optional();
        const w = length(this.raw());
        const h = length(this.raw());
        if (w === null || h === null) this.fail('a rule without its size');
        const ml = `<mspace class="tex-rule" width="${w}em" height="${h}em"></mspace>`;
        const r = raise === null ? null : length(raise, true);
        return ord(r ? raised(ml, r) : ml);
      }
      case 'pmod': return ord(mrow(`${space(1)}${mo('(')}${mi('mod')}${space(0.3333)}${this.arg().ml}${mo(')')}`));
      case 'mod': return ord(mrow(`${space(1)}${mi('mod')}${space(0.3333)}${this.arg().ml}`));
      case 'bmod': return { kind: 'op', ml: mo('mod', ' lspace="0.2222em" rspace="0.2222em"') };
      case 'phantom': return ord(`<mphantom>${this.arg().ml}</mphantom>`);
      case 'hphantom': return ord(`<mpadded height="0" depth="0"><mphantom>${this.arg().ml}</mphantom></mpadded>`);
      case 'vphantom': return ord(`<mpadded width="0"><mphantom>${this.arg().ml}</mphantom></mpadded>`);
      case 'smash': {
        const which = this.optional() || 'tb';
        const h = which.includes('t') ? ' height="0"' : '';
        const d = which.includes('b') ? ' depth="0"' : '';
        return ord(`<mpadded${h}${d}>${this.arg().ml}</mpadded>`);
      }
      case 'llap': case 'mathllap': case 'rlap': case 'mathrlap': case 'clap': case 'mathclap': {
        const side = name.replace(/^math/, '')[0];
        return ord(`<mpadded width="0"><mrow class="tex-${side}lap">${this.arg().ml}</mrow></mpadded>`);
      }
      case 'raisebox': {
        const em = length(this.raw(), true);
        if (em === null) this.fail('\\raisebox without a length');
        return ord(raised(this.text(this.raw(), ''), em));
      }
      case 'raise': case 'lower': {
        const em = length(this.rawLength(false), true);
        if (em === null) this.fail(`\\${name} without a length`);
        return ord(raised(this.arg().ml, name === 'lower' ? -em : em));
      }
      case 'vcenter': return ord(`<mtable class="tex-vcenter"><mtr><mtd>${this.arg().ml}</mtd></mtr></mtable>`);
      case 'reflectbox': return ord(`<mrow class="tex-reflect">${this.text(this.raw(), '')}</mrow>`);
      case 'pmb': return ord(`<mrow class="tex-pmb">${this.arg().ml}</mrow>`);
      case 'substack': {
        this.expect('{');
        const rows = this.rows((t) => t.t === '}');
        this.expect('}');
        return ord(table(rows, { cols: 'c', display: false, cls: 'tex-matrix tex-small' }, this.ctx));
      }
      case 'sideset': return this.sideset();
      case 'prescript': {
        const sup = this.arg();
        const sub = this.arg();
        const base = this.arg();
        return ord(`<mmultiscripts>${base.ml}<mprescripts></mprescripts>${sub.ml}${sup.ml}</mmultiscripts>`);
      }
      case 'tag': {
        const star = this.s[this.i] === '*';
        if (star) this.i++;
        const label = this.raw();
        const text = star ? label : `(${label})`;
        this.ctx.rowTag = { text, ml: this.text(text, '') };
        return null;
      }
      case 'notag': case 'nonumber': this.ctx.rowTag = null; return null;
      case 'label': this.ctx.rowLabels.push(this.raw().trim()); return null;
      case 'ref': case 'eqref': {
        const key = this.raw().trim();
        const got = this.ctx.labels.has(key) ? this.ctx.labels.get(key) : this.ctx.doc.labels.get(key);
        if (got === undefined) this.ctx.unresolved = true;
        // A tag's text is drawn again where it is referred to, a \ref in
        // it too, as LaTeX follows it: \tag{$\ref{a}'$} is (1′). A tag
        // that comes back to itself is ??. Each copy is charged, so tags
        // that refer to each other twice over stop at the formula's bound.
        const seen = this.ctx.refs.has(key);
        const text = got === undefined || seen ? '??' : got;
        const shown = name === 'eqref' ? `(${text})` : text;
        // Drawn again as a macro's text is: it counts as an expansion, and
        // the text references draw again in one formula is bounded as a
        // macro's is, so tags that refer to others twice over stop there.
        if (++this.ctx.expansions > MAX_EXPANSIONS) this.fail('too many macro expansions');
        this.ctx.refText += shown.length;
        if (this.ctx.refText > MAX_EXPANDED) this.fail('references that draw too much');
        this.charge(shown.length + REF_WORK);
        if (seen) return ord(this.text(shown, ''));
        this.ctx.refs.add(key);
        try {
          return ord(this.text(shown, ''));
        } finally {
          this.ctx.refs.delete(key);
        }
      }
      case 'hspace': case 'kern': case 'mkern': case 'mskip': case 'hskip': {
        if (this.s[this.i] === '*') this.i++;
        this.skipSpace();
        const braced = name === 'hspace' || this.s[this.i] === '{';
        const em = length(this.rawLength(braced), true);
        return em === null ? null : ord(space(em));
      }
      case 'verb': return ord(this.verb());
      case 'char': return this.charCode();
      case 'mathchoice': {
        const choices = [this.raw(), this.raw(), this.raw(), this.raw()];
        const pick = this.level >= 2 ? 3 : this.level === 1 ? 2 : this.ctx.display ? 0 : 1;
        return ord(mrow(join(this.sub(choices[pick]))));
      }
      case 'begingroup': {
        const items = this.inGroup(() => this.list((t) => this.isCmd(t, 'endgroup')));
        if (!this.isCmd(this.read(), 'endgroup')) this.fail('\\begingroup without \\endgroup');
        return ord(mrow(join(items)));
      }
      case 'endgroup': this.fail('\\endgroup without \\begingroup'); break;
      case 'def': case 'gdef': case 'edef': case 'xdef': this.def(name, false); return null;
      case 'newcommand': case 'renewcommand': case 'providecommand': this.newcommand(name); return null;
      case 'let': this.let(false, false); return null;
      case 'futurelet': this.let(false, true); return null;
      case 'global': {
        const t = this.readRaw();
        if (this.isCmd(t, 'def', 'gdef', 'edef', 'xdef')) this.def(t.v, true);
        else if (this.isCmd(t, 'let')) this.let(true, false);
        else this.fail('\\global before something that is not a definition');
        return null;
      }
      case 'matrix': case 'pmatrix': case 'bordermatrix': return this.plainMatrix(name);
      case 'ce': case 'pu': {
        const src = this.raw();
        let tex;
        try {
          tex = name === 'ce' ? ceToTex(src) : puToTex(src);
        } catch {
          this.fail(`\\${name} it cannot read`);
        }
        // What \ce writes is read again, as a macro's text is.
        this.charge(tex.length);
        return ord(mrow(join(this.sub(tex))));
      }
      case 'cline': this.raw(); return null;
      case 'hline': case 'hdashline': case 'relax': case 'allowbreak': case 'nobreak':
      case 'strut': case 'mathstrut': case 'limits': case 'nolimits': case 'displaylimits':
      case 'expandafter': case 'noexpand': case 'long': case 'protect':
        return null;
      default:
    }
    // A command this does not know: shown by name, where it stands, so
    // the rest of the formula is still drawn and the gap is visible.
    return unknown('\\' + name);
  }

  // color reads a colour argument, with an optional model before it, and
  // answers with what may go in an attribute, or null.
  color() {
    const model = this.optional();
    const spec = this.raw().trim();
    if (model !== null) return colorFromModel(model.trim(), spec);
    if (this.ctx.colors.has(spec)) return this.ctx.colors.get(spec);
    if (has(T.COLOR_NAMES, spec)) return T.COLOR_NAMES[spec];
    if (CSS_COLOR.test(spec)) return spec;
    const m = HEX.exec(spec);
    return m ? `#${m[1].toLowerCase()}` : null;
  }

  // rawLength reads the length after \hspace (braced) or \kern (bare).
  rawLength(braced) {
    if (braced) return this.raw();
    this.skipSpace();
    const m = /[-+]?\s*\d*\.?\d+\s*[a-z]{2}/y;
    m.lastIndex = this.i;
    const got = m.exec(this.s);
    if (!got) this.fail('a missing length');
    this.i += got[0].length;
    return got[0];
  }

  font_(font) {
    const was = this.font;
    this.font = font;
    try {
      return this.arg();
    } finally {
      this.font = was;
    }
  }

  // mathclass draws \mathbin{x} and its kin: one character as an operator
  // with the spacing of the class, anything else with that space around it.
  mathclass([kind, before, after], ordinary) {
    const body = this.arg();
    const tok = /^<(mi|mo|mn)(?: [^>]*)?>([^<]*)<\/\1>$/.exec(body.ml);
    if (ordinary) return ord(tok ? `<mi>${tok[2]}</mi>` : body.ml);
    if (tok) return { kind, ml: `<mo lspace="${before}em" rspace="${after}em">${tok[2]}</mo>` };
    return { kind, ml: mrow(space(before) + body.ml + space(after)) };
  }

  genfrac() {
    const delim = (src) => {
      const s = src.trim();
      if (s === '' || s === '.') return '';
      if (has(DELIM, s)) return DELIM[s];
      if (DELIM_CHARS.has(s)) return s;
      this.fail('\\genfrac with a delimiter it cannot draw');
      return '';
    };
    const open = delim(this.raw());
    const close = delim(this.raw());
    const thickSrc = this.raw().trim();
    let thick = '';
    if (thickSrc !== '') {
      const em = length(thickSrc);
      if (em === null) this.fail('\\genfrac with a thickness it cannot read');
      thick = ` linethickness="${em}em"`;
    }
    const style = this.raw().trim();
    const num = this.arg();
    const den = this.arg();
    let ml = `<mfrac${thick}>${num.ml}${den.ml}</mfrac>`;
    if (open || close) ml = mrow(fence(open, 'prefix') + ml + fence(close, 'postfix'));
    if (/^[0-3]$/.test(style)) {
      const level = +style;
      ml = `<mstyle displaystyle="${level === 0 ? 'true' : 'false'}" scriptlevel="${Math.max(0, level - 1)}">${ml}</mstyle>`;
    }
    return ord(ml);
  }

  // sideset draws \sideset{_a^b}{_c^d}\sum: scripts on both sides of the
  // operator, and its limits still under and over it.
  sideset() {
    const scripts = (src) => {
      const p = new Parser(src, this.ctx);
      p.depth = this.depth;
      let sub = EMPTY;
      let sup = EMPTY;
      for (;;) {
        const t = p.read();
        if (!t) break;
        if (t.t === '_') sub = p.arg().ml;
        else if (t.t === '^') sup = p.arg().ml;
        else if (t.t === '\'') sup = mo('′');
        else p.fail('\\sideset with something that is not a script');
      }
      return sub + sup;
    };
    const pre = scripts(this.raw());
    const post = scripts(this.raw());
    const base = this.atom();
    if (!base) this.fail('\\sideset without an operator');
    const b = (base.kind === 'bigop' || base.kind === 'int') && base.ch !== undefined ? mo(base.ch, ' movablelimits="false"') : build(base) || EMPTY;
    return { kind: 'bigop', limits: null, ml: `<mmultiscripts>${b}${post}<mprescripts></mprescripts>${pre}</mmultiscripts>` };
  }

  // verb reads \verb|...|: everything up to the next delimiter, as typed.
  verb() {
    const star = this.s[this.i] === '*';
    if (star) this.i++;
    const d = this.s[this.i];
    if (!d || /[A-Za-z\s]/.test(d)) this.fail('\\verb without a delimiter');
    const end = this.s.indexOf(d, this.i + 1);
    if (end < 0) this.fail('\\verb without its closing delimiter');
    const body = this.s.slice(this.i + 1, end);
    this.i = end + 1;
    if (/[\u0000-\u001f\u007f]/.test(body)) this.fail('a control character');
    const text = body.replace(/ /g, star ? '␣' : '\u00a0');
    return `<mtext class="tex-tt">${escapeHtml(text)}</mtext>`;
  }

  // charCode reads \char"263A, \char'101, \char`A and \char65.
  charCode() {
    this.skipSpace();
    const m = /"([0-9A-Fa-f]{1,6})|'([0-7]{1,8})|`(\\?.)|(\d{1,7})/uy;
    m.lastIndex = this.i;
    const got = m.exec(this.s);
    if (!got) this.fail('\\char without a number');
    this.i += got[0].length;
    let cp;
    if (got[1]) cp = parseInt(got[1], 16);
    else if (got[2]) cp = parseInt(got[2], 8);
    else if (got[3]) cp = [...got[3]].pop().codePointAt(0);
    else cp = parseInt(got[4], 10);
    if (!(cp >= 0x20 && cp <= 0x10FFFF) || (cp >= 0x7F && cp < 0xA0) || (cp >= 0xD800 && cp <= 0xDFFF)) this.fail('\\char out of range');
    return this.char(String.fromCodePoint(cp), true);
  }

  // text draws the inside of \text{...}: words as <mtext>, with $...$
  // and \(...\) inside it drawn as maths again.
  text(src, cls) {
    if (++this.depth > MAX_DEPTH) this.fail('nesting too deep');
    try {
      return this.textBody(src, cls);
    } finally {
      this.depth--;
    }
  }

  textBody(src, cls) {
    const p = new Parser(src, this.ctx);
    const parts = [];
    let run = '';
    const styles = (cls || '').split(' ').filter(Boolean);
    const smallCaps = styles.includes('sc');
    const shown = styles.filter((c) => c !== 'sc').join(' ');
    const attr = shown ? ` class="${shown}"` : '';
    const flush = () => {
      if (!run) return;
      // Spaces at either end of an <mtext> are trimmed by the browser,
      // and "\text{ if }" means them: they become no-break spaces.
      let words = run.normalize('NFC').replace(/^ +| +$/g, (sp) => '\u00a0'.repeat(sp.length));
      // -- and --- are an en and an em dash, as in LaTeX's text fonts.
      // Its typewriter font has no such ligature.
      if (!styles.includes('tex-tt')) words = words.replace(/---/g, '—').replace(/--/g, '–');
      if (smallCaps) words = [...words].map((ch) => (has(T.SMALL_CAPS, ch) ? T.SMALL_CAPS[ch] : ch)).join('');
      parts.push(`<mtext${attr}>${escapeHtml(words)}</mtext>`);
      run = '';
    };
    // accent puts a combining mark on the letter that follows the accent
    // command: \'e, \'{e}, \c{c}, \^\i.
    const accent = (mark) => {
      while (p.s[p.i] === ' ') p.i++;
      let target;
      if (p.s[p.i] === '{') {
        target = p.raw();
      } else if (p.s[p.i] === '\\') {
        const m = /\\([A-Za-z]+)/y;
        m.lastIndex = p.i;
        const got = m.exec(p.s);
        if (!got || !has(T.TEXT_CHARS, got[1])) p.fail('a text accent on something it cannot accent');
        p.i += got[0].length;
        target = T.TEXT_CHARS[got[1]];
      } else {
        target = p.s[p.i] === undefined ? '' : String.fromCodePoint(p.s.codePointAt(p.i));
        p.i += target.length;
      }
      target = target.replace(/^\\i$/, 'ı').replace(/^\\j$/, 'ȷ');
      const chars = [...target];
      if (chars.length) run += chars[0] + mark + chars.slice(1).join('');
    };
    while (p.i < p.s.length) {
      const c = p.s[p.i];
      if (c === '\\') {
        const start = p.i;
        const word = /\\([A-Za-z@]+)/y;
        word.lastIndex = p.i;
        const m = word.exec(p.s);
        if (m && m[1].length > MAX_NAME) p.fail('a command name too long');
        if (!m) {
          const next = p.s[p.i + 1];
          if (next === undefined) p.fail('a backslash at the end of \\text');
          p.i += 2;
          if (has(T.TEXT_ACCENTS, next)) {
            accent(T.TEXT_ACCENTS[next]);
            continue;
          }
          if (next === '(') {
            const end = p.s.indexOf('\\)', p.i);
            if (end < 0) p.fail('an unclosed \\( in \\text');
            flush();
            parts.push(mrow(join(this.sub(p.s.slice(p.i, end)))));
            p.i = end + 2;
            continue;
          }
          run += next === '\\' || next === ',' || next === ';' || next === ':' || /\s/.test(next) ? ' ' : next;
          continue;
        }
        p.i += m[0].length;
        const name = m[1];
        if (name.length === 1 && has(T.TEXT_ACCENTS, name)) {
          accent(T.TEXT_ACCENTS[name]);
          continue;
        }
        if (name === 'textcircled') {
          const inner = p.raw();
          run += ([...inner].length === 1 && circled(inner)) || inner;
          continue;
        }
        if (has(T.TEXT_CHARS, name)) {
          run += T.TEXT_CHARS[name];
          continue;
        }
        if (has(T.TEXT, name)) {
          // \textbf inside \text: its braced argument, in its style.
          const inner = p.raw();
          flush();
          parts.push(this.text(inner, textStyle(cls, name)));
          continue;
        }
        if (name === 'verb') {
          flush();
          parts.push(p.verb());
          continue;
        }
        if (name === 'TextOrMath') {
          const t = p.macroArg();
          p.macroArg();
          p.splice(start, p.i, `{${t}}`);
          continue;
        }
        // A macro the formula or the reply defined is expanded here too.
        const ctx = this.ctx;
        const user = ctx.local.get(name) || ctx.pending.get(name) || ctx.doc.macros.get(name);
        if (user && !user.fn) {
          if (++ctx.expansions > MAX_EXPANSIONS) p.fail('too many macro expansions');
          // The arguments are read first: the splice ends after them.
          const args = p.macroArgs(user);
          p.splice(start, p.i, p.substitute(user.body, args));
          continue;
        }
        flush();
        parts.push(`<mtext class="tex-unknown">${escapeHtml(m[0])}</mtext>`);
        continue;
      }
      if (c === '$') {
        const end = p.s.indexOf('$', p.i + 1);
        if (end < 0) p.fail('an unclosed $ in \\text');
        flush();
        parts.push(mrow(join(this.sub(p.s.slice(p.i + 1, end)))));
        p.i = end + 1;
        continue;
      }
      if (c === '{' || c === '}') {
        p.i++;
        continue;
      }
      if (c === '~') {
        run += '\u00a0';
        p.i++;
        continue;
      }
      const ch = String.fromCodePoint(p.s.codePointAt(p.i));
      if (/[\u0000-\u001f\u007f]/.test(ch) && ch !== '\n' && ch !== '\t') p.fail('a control character');
      run += ch === '\n' || ch === '\t' ? ' ' : ch;
      p.i += ch.length;
    }
    flush();
    if (parts.length === 0) return '<mtext></mtext>';
    return parts.length === 1 ? parts[0] : mrow(parts.join(''));
  }

  accent([ch, stretchy], tag) {
    const body = this.arg();
    const accent = tag === 'mover' ? ' accent="true"' : ' accentunder="true"';
    return ord(`<${tag}${accent}>${mrow(body.ml)}${mo(ch, ` stretchy="${stretchy}"`)}</${tag}>`);
  }

  // brace draws \overbrace and its kin, which take their label as a
  // limit: \underbrace{x}_{n}.
  brace([ch, tag]) {
    const body = this.arg();
    return { kind: 'brace', under: tag === 'munder', ml: `<${tag}>${mrow(body.ml)}${mo(ch, ' stretchy="true"')}</${tag}>` };
  }

  xarrow(ch) {
    const below = this.optional();
    const above = this.arg();
    const arrow = mo(ch, ' stretchy="true"');
    const over = `<mrow class="tex-xlabel">${above.ml}</mrow>`;
    if (below === null) return { kind: 'op', ml: `<mover>${arrow}${over}</mover>` };
    const under = `<mrow class="tex-xlabel">${join(this.sub(below))}</mrow>`;
    return { kind: 'op', ml: `<munderover>${arrow}${under}${over}</munderover>` };
  }

  big(name) {
    const size = BIG[name];
    const ch = this.delimiter();
    if (!ch) return null;
    const side = name.slice(-1);
    const form = side === 'l' ? ' form="prefix"' : side === 'r' ? ' form="postfix"' : '';
    let kind = 'ord';
    if (side === 'l') kind = 'open';
    else if (side === 'r') kind = 'close';
    else if (side === 'm') kind = 'op';
    else if (OPENING.has(ch)) kind = 'open';
    else if (CLOSING.has(ch)) kind = 'close';
    return { kind, ml: mo(ch, `${form} stretchy="true" symmetric="true" minsize="${size}em" maxsize="${size}em"`) };
  }

  // delimiter reads what follows \left, \right or \big: its character,
  // or '' for the empty delimiter ".".
  delimiter() {
    const t = this.read();
    if (!t) this.fail('a missing delimiter');
    if (t.t === 'ch' && t.v === '.') return '';
    if (t.t === 'ch' && DELIM_CHARS.has(t.v)) return t.v;
    const key = t.t === 'cmd' ? '\\' + t.v : t.v;
    if (!has(DELIM, key)) this.fail('an unknown delimiter');
    return DELIM[key];
  }

  leftRight() {
    let ml = fence(this.delimiter(), 'prefix');
    for (;;) {
      ml += join(this.list((t) => this.isCmd(t, 'right', 'middle')));
      const t = this.read();
      if (!t) this.fail('\\left without \\right');
      if (t.v === 'middle') {
        const ch = this.delimiter();
        // Its form is given, so the browser's operator table, which has
        // no infix bar, cannot give it the spaces: TeX's are thin.
        if (ch) ml += mo(ch, ' fence="true" form="infix" stretchy="true" lspace="0.05em" rspace="0.05em"');
        continue;
      }
      ml += fence(this.delimiter(), 'postfix');
      // An opening bracket to a function before it, \sin\left(x\right),
      // and a closed one to a sign after it, \left(x\right) - 1.
      return { kind: 'open', fenced: true, ml: mrow(ml) };
    }
  }

  environment() {
    const name = this.raw().trim();
    if (name === 'CD') return this.cd();
    if (!has(ENV, name)) this.fail(`an unknown environment ${name}`);
    const env = ENV[name];
    // [t], [b] or [c] after \begin{array} or \begin{aligned} places the
    // block against the baseline. It is not drawn, and only those three
    // are read as it: \begin{aligned}[a, b] starts with an interval.
    const place = /^\s*\[\s*[tbc]\s*\]/.exec(this.s.slice(this.i, this.i + 16));
    if (place && env.placed) this.i += place[0].length;
    if (env.arg) this.raw();
    let cols = env.cols;
    let vlines = null;
    if (env.spec) {
      ({ cols, lines: vlines } = colSpec(this.raw()));
    } else if (env.starred) {
      const o = this.optional();
      if (o !== null) {
        if (!/^\s*[lcr]\s*$/.test(o)) this.fail('a matrix alignment it cannot draw');
        cols = o.trim();
      }
    }
    const was = this.level;
    if (env.script) this.level = Math.max(this.level, 1);
    let rows;
    try {
      rows = this.inGroup(() => this.rows((t) => this.isCmd(t, 'end'), Boolean(env.tags)));
    } finally {
      this.level = was;
    }
    if (!this.isCmd(this.read(), 'end')) this.fail(`\\begin{${name}} without \\end`);
    if (this.raw().trim() !== name) this.fail(`\\begin{${name}} closed by another \\end`);
    let ml = table(rows, { ...env, cols, vlines }, this.ctx);
    if (env.script) ml = `<mstyle displaystyle="false" scriptlevel="1">${ml}</mstyle>`;
    if (env.open || env.close) ml = mrow(fence(env.open, 'prefix') + ml + fence(env.close, 'postfix'));
    return ord(ml);
  }

  // plainMatrix reads the plain TeX forms: \matrix{a & b \cr c & d},
  // \pmatrix{...}, and \bordermatrix, whose first row and column label
  // the rows and columns of the matrix inside the brackets.
  plainMatrix(name) {
    const brackets = name === 'bordermatrix' ? this.optional() : null;
    this.expect('{');
    const rows = this.rows((t) => t.t === '}');
    this.expect('}');
    const ml = table(rows, { cols: 'c', cls: 'tex-matrix', border: name === 'bordermatrix', square: brackets !== null && brackets.includes('[') }, this.ctx);
    return ord(name === 'pmatrix' ? mrow(fence('(', 'prefix') + ml + fence(')', 'postfix')) : ml);
  }

  // cd reads a commutative diagram: rows of objects joined by @>>>,
  // @<<<, @= and @., and rows of @VVV, @AAA, @| and @. between them.
  cd() {
    let end = -1;
    let depth = 0;
    for (let j = this.i; j < this.s.length; j++) {
      const c = this.s[j];
      if (c === '\\' && depth === 0 && this.s.startsWith('\\end{CD}', j)) {
        end = j;
        break;
      }
      if (c === '\\') j++;
      else if (c === '{') depth++;
      else if (c === '}') depth--;
    }
    if (end < 0) this.fail('\\begin{CD} without \\end{CD}');
    const body = this.s.slice(this.i, end);
    this.i = end + '\\end{CD}'.length;
    const lines = splitTop(body, '\\\\');
    if (lines.length > 1 && lines[lines.length - 1].trim() === '') lines.pop();
    const draw = (src) => mrow(join(this.sub(src || '')));
    const read = lines.map((line) => cdRow(line) || this.fail('a diagram row it cannot read'));
    // A diagram is a table: its cells count as a table's do.
    countCells(this.ctx, read.reduce((n, cells) => n + cells.items.length, 0));
    const rows = read.map((cells) => {
      const tds = [];
      const td = (ml) => tds.push(`<mtd class="tex-center" columnalign="center">${ml}</mtd>`);
      if (cells.vertical) {
        cells.items.forEach((c, k) => {
          if (k > 0) tds.push('<mtd></mtd>');
          if (c.v === 'V' || c.v === 'A') {
            const arrow = mo(c.v === 'V' ? '↓' : '↑', ' stretchy="true" minsize="2.4em"');
            td(`<mrow class="tex-cd-side">${draw(c.left)}</mrow>${arrow}<mrow class="tex-cd-side">${draw(c.right)}</mrow>`);
          } else if (c.v === '|') {
            td(mo('‖', ' stretchy="true" minsize="2.4em"'));
          } else {
            td('');
          }
        });
      } else {
        for (const c of cells.items) {
          if (c.obj !== undefined) td(draw(c.obj));
          else if (c.h === '>' || c.h === '<') {
            // The arrow is as long as its labels, and at least 2em: a space
            // that wide under the lower label sets that, out of sight.
            const arrow = mo(c.h === '>' ? '→' : '←', ' stretchy="true"');
            const below = c.below.trim() ? `<munder>${draw(c.below)}<mspace width="2em"></mspace></munder>` : '<mspace width="2em"></mspace>';
            td(`<munderover>${arrow}<mrow class="tex-xlabel">${below}</mrow><mrow class="tex-xlabel">${draw(c.above)}</mrow></munderover>`);
          } else if (c.h === '=') {
            td('<mpadded voffset="0.15em"><mspace class="tex-cd-eq" width="2.5em" height="0.2em"></mspace></mpadded>');
          } else {
            td('');
          }
        }
      }
      return `<mtr>${tds.join('')}</mtr>`;
    });
    return ord(`<mtable class="tex-cd" displaystyle="true">${rows.join('')}</mtable>`);
  }
}

// countCells counts a table's cells toward its formula's bound, and
// charges drawing them to the formula's work and the reply's.
function countCells(ctx, n) {
  ctx.cells += n;
  if (ctx.cells > MAX_CELLS) throw new TexError('a table too large to draw');
  ctx.work += n * CELL_WORK;
  ctx.doc.work += n * CELL_WORK;
  if (ctx.work > MAX_FORMULA_WORK || ctx.doc.work > MAX_DOC_WORK) throw new TexError('tables too large to draw');
}

// cdRow reads one row of a commutative diagram: either objects and the
// horizontal arrows between them, or the vertical arrows between two
// rows of objects. Null for a row it cannot read.
function cdRow(line) {
  const items = [];
  let vertical = false;
  let obj = '';
  const object = () => {
    items.push({ obj: obj.trim() });
    obj = '';
  };
  for (let j = 0; j < line.length;) {
    const c = line[j];
    if (c === '\\') {
      obj += line.slice(j, j + 2);
      j += 2;
      continue;
    }
    if (c === '{') {
      const close = matchBrace(line, j);
      if (close < 0) return null;
      obj += line.slice(j, close + 1);
      j = close + 1;
      continue;
    }
    if (c !== '@') {
      obj += c;
      j++;
      continue;
    }
    const kind = line[j + 1];
    j += 2;
    if (kind === '>' || kind === '<' || kind === 'V' || kind === 'A') {
      const a = readUntil(line, j, kind);
      const b = a && readUntil(line, a.end, kind);
      if (!b) return null;
      j = b.end;
      if (kind === 'V' || kind === 'A') {
        vertical = true;
        items.push({ v: kind, left: a.text, right: b.text });
        obj = '';
      } else {
        object();
        items.push({ h: kind, above: a.text, below: b.text });
      }
    } else if (kind === '=') {
      object();
      items.push({ h: '=' });
    } else if (kind === '|') {
      vertical = true;
      items.push({ v: '|' });
      obj = '';
    } else if (kind === '.') {
      // An empty arrow: vertical in a row with no objects, else horizontal.
      if (obj.trim() === '' && (items.length === 0 || items[items.length - 1].v !== undefined)) {
        vertical = true;
        items.push({ v: '.' });
        obj = '';
      } else {
        object();
        items.push({ h: '.' });
      }
    } else {
      return null;
    }
  }
  if (!vertical) object();
  return { vertical, items };
}

// textStyle is the style of a text command's argument inside text of
// style outer: the two combine, as in LaTeX. \textsf{\textbf{H}} is bold
// sans serif, and \emph inside \emph is upright.
function textStyle(outer, name) {
  const styles = new Set((outer || '').split(' ').filter(Boolean));
  const add = T.TEXT[name];
  if (name === 'emph' && styles.has('tex-it')) styles.delete('tex-it');
  else if (name === 'textnormal') styles.clear();
  else if (name === 'textup') styles.delete('tex-it');
  else if (name === 'textmd') styles.delete('tex-bf');
  else if (name === 'textrm') ['tex-sf', 'tex-tt'].forEach((c) => styles.delete(c));
  else if (add) {
    if (add === 'tex-sf') styles.delete('tex-tt');
    if (add === 'tex-tt') styles.delete('tex-sf');
    styles.add(add);
  }
  return [...styles].join(' ');
}

// matchBrace is the index of the } that closes the { at open, or -1.
function matchBrace(s, open) {
  let depth = 0;
  for (let j = open; j < s.length; j++) {
    if (s[j] === '\\') {
      j++;
      continue;
    }
    if (s[j] === '{') depth++;
    else if (s[j] === '}' && --depth === 0) return j;
  }
  return -1;
}

// splitTop splits s at sep where it is not inside braces.
function splitTop(s, sep) {
  const out = [];
  let depth = 0;
  let last = 0;
  for (let j = 0; j < s.length; j++) {
    if (depth === 0 && s.startsWith(sep, j)) {
      out.push(s.slice(last, j));
      j += sep.length - 1;
      last = j + 1;
      continue;
    }
    if (s[j] === '\\') j++;
    else if (s[j] === '{') depth++;
    else if (s[j] === '}') depth--;
  }
  out.push(s.slice(last));
  return out;
}

// readUntil reads from i to the next c outside braces.
function readUntil(s, i, c) {
  let depth = 0;
  for (let j = i; j < s.length; j++) {
    if (s[j] === '\\') j++;
    else if (s[j] === '{') depth++;
    else if (s[j] === '}') depth--;
    else if (s[j] === c && depth === 0) return { text: s.slice(i, j), end: j + 1 };
  }
  return null;
}

// raised moves ml up by em (down if negative), and keeps the room it
// needs above or below the line.
function raised(ml, em) {
  if (em === 0) return ml;
  const pad = em > 0 ? `padding-top:${em}em` : `padding-bottom:${-em}em`;
  return `<mpadded voffset="${em}em" style="${pad}">${ml}</mpadded>`;
}

// circled is the circled form of a letter or digit, for \textcircled.
function circled(ch) {
  const cp = ch.codePointAt(0);
  if (cp >= 0x61 && cp <= 0x7A) return String.fromCodePoint(0x24D0 + cp - 0x61);
  if (cp >= 0x41 && cp <= 0x5A) return String.fromCodePoint(0x24B6 + cp - 0x41);
  if (cp >= 0x31 && cp <= 0x39) return String.fromCodePoint(0x2460 + cp - 0x31);
  if (cp === 0x30) return '⓪';
  return null;
}

// colSpec reads an array's column specification: the alignment of each
// column, and the rule before each column and after the last, as
// 'solid' for | and 'dashed' for :.
function colSpec(spec) {
  let s = spec;
  // *{3}{c} is ccc. Each repeat is sized before it is made: nested
  // repeats multiply, and *{50}{*{50}{*{50}{cc}}} is 250,000 columns.
  for (let guard = 0; guard < 10 && s.includes('*'); guard++) {
    s = s.replace(/\*\s*\{\s*(\d{1,2})\s*\}\s*\{([^{}]*)\}/, (m, n, x) => {
      const k = Math.min(+n, 50);
      if (s.length - m.length + x.length * k > MAX_SPEC) throw new TexError('a column specification too long to draw');
      return x.repeat(k);
    });
  }
  let cols = '';
  const lines = [];
  for (let j = 0; j < s.length; j++) {
    const c = s[j];
    if (/\s/.test(c)) continue;
    if (c === '|') {
      lines[cols.length] = 'solid';
      continue;
    }
    if (c === ':') {
      lines[cols.length] = lines[cols.length] || 'dashed';
      continue;
    }
    if ('lcr'.includes(c)) {
      cols += c;
      continue;
    }
    if ('pmbw@!><'.includes(c)) {
      // p{width} and its kin are text columns, set left; @{...} and the
      // rest change the space between columns and are not drawn.
      const open = s.indexOf('{', j);
      const close = open < 0 ? -1 : matchBrace(s, open);
      if (close < 0) throw new TexError('a column specification this cannot draw');
      if ('pmbw'.includes(c)) cols += 'l';
      j = close;
      continue;
    }
    throw new TexError('a column specification this cannot draw');
  }
  if (!cols || cols.length > 100) throw new TexError('an array with no columns, or too many');
  return { cols, lines };
}

// Built in commands whose expansion depends on what follows them.
const PRIMITIVES = {
  '@ifstar': (p) => {
    const yes = p.macroArg();
    const no = p.macroArg();
    if (!p.nextIs('*')) return no;
    p.skipSpace();
    p.i++;
    return yes;
  },
  '@ifnextchar': (p) => {
    const t = p.readRaw();
    if (!t) p.fail('\\@ifnextchar without a character');
    const c = p.s.slice(t.start, p.i);
    const yes = p.macroArg();
    const no = p.macroArg();
    p.skipSpace();
    return p.s.startsWith(c, p.i) ? yes : no;
  },
  '@firstoftwo': (p) => {
    const a = p.macroArg();
    p.macroArg();
    return a;
  },
  '@secondoftwo': (p) => {
    p.macroArg();
    return p.macroArg();
  },
  TextOrMath: (p) => {
    p.macroArg();
    return `{${p.macroArg()}}`;
  },
  qty: quantity,
  quantity,
  dv: (p) => derivative(p, '\\mathrm{d}'),
  derivative: (p) => derivative(p, '\\mathrm{d}'),
  pdv: (p) => derivative(p, '\\partial'),
  partialderivative: (p) => derivative(p, '\\partial'),
  fdv: (p) => derivative(p, '\\delta'),
  functionalderivative: (p) => derivative(p, '\\delta'),
  dd: differential,
  differential,
  expval: expectation,
  ev: expectation,
  expectationvalue: expectation,
  Braket: (p) => `\\left\\langle ${middleBars(p.macroArg())}\\right\\rangle `,
  set: (p) => `\\{${firstBar(p.macroArg())}\\}`,
  Set: (p) => `\\left\\{\\:${middleBars(p.macroArg())}\\:\\right\\} `,
  odv: (p) => derivative(p, '\\mathrm{d}'),
};

// \qty(x), \qty[x], \qty|x| and \qty{x}: the brackets sized to what is
// inside them.
function quantity(p) {
  p.skipSpace();
  const c = p.s[p.i];
  if (c === '{') return `\\left\\{ ${p.raw()}\\right\\} `;
  const pairs = { '(': [')', '(', ')'], '[': [']', '[', ']'], '|': ['|', '\\lvert', '\\rvert'] };
  if (!has(pairs, c)) return '';
  const [close, l, r] = pairs[c];
  let depth = 0;
  let brace = 0;
  for (let j = p.i + 1; j < p.s.length; j++) {
    const d = p.s[j];
    if (d === '\\') {
      j++;
      continue;
    }
    if (d === '{') brace++;
    else if (d === '}') brace--;
    else if (brace === 0 && d === c && c !== close) depth++;
    else if (brace === 0 && d === close) {
      if (depth > 0) {
        depth--;
        continue;
      }
      const inner = p.s.slice(p.i + 1, j);
      p.i = j + 1;
      return `\\left${l} ${inner}\\right${r} `;
    }
  }
  p.fail('\\qty without its closing bracket');
  return '';
}

// \dv{f}{x}, \dv[n]{f}{x} and \dv{x}; \pdv{f}{x}{y} as well. With a
// star the function follows the operator: \odv*{f}{x} is d/dx f.
function derivative(p, d) {
  const star = p.nextIs('*');
  if (star) {
    p.skipSpace();
    p.i++;
  }
  const n = p.optional();
  const args = [p.macroArg()];
  while (args.length < (d === '\\partial' ? 3 : 2) && p.nextIs('{')) args.push(p.macroArg());
  const power = n === null ? '' : `^{${n}}`;
  // \pdv{f}{x,y} is the mixed partial, ∂²f/∂x∂y.
  const vars = d === '\\partial' && n === null ? splitCommas(args[args.length - 1]) : [];
  if (vars.length > 1 && args.length <= 2) {
    const top = `${d}^{${vars.length}}`;
    const bottom = vars.map((v) => `${d} ${v}`).join('\\,');
    if (args.length === 1) return `\\frac{${top}}{${bottom}}`;
    return star ? `\\frac{${top}}{${bottom}}${args[0]}` : `\\frac{${top} ${args[0]}}{${bottom}}`;
  }
  if (args.length === 1) return `\\frac{${d}${power}}{${d} ${args[0]}${power}}`;
  if (args.length === 2 && star) return `\\frac{${d}${power}}{${d} ${args[1]}${power}}${args[0]}`;
  if (args.length === 2) return `\\frac{${d}${power} ${args[0]}}{${d} ${args[1]}${power}}`;
  return `\\frac{${d}^{2} ${args[0]}}{${d} ${args[1]}\\,${d} ${args[2]}}`;
}

// plainWord is the text of a word drawn as upright letters, thin spaces
// and operator characters only, or null: \operatorname*{arg\,max} is
// "arg max". A single <mi> letter is italic, and a wider space would be
// drawn thin: \mathop{\alpha} and arg\quad max stay as drawn.
function plainWord(ml) {
  const inner = /^<mrow>(.*)<\/mrow>$/.exec(ml);
  const body = inner ? inner[1] : ml;
  if (!/^(?:<mi mathvariant="normal">[^<&]+<\/mi>|<mi>[^<&]{2,}<\/mi>|<mo>[^<&]+<\/mo>|<mspace width="0\.1667em"><\/mspace>)+$/.test(body)) return null;
  return body.replace(/<mspace[^>]*><\/mspace>/g, '\u2009').replace(/<[^>]+>/g, '');
}

// splitCommas cuts x,y at the commas outside braces, brackets and sets:
// (u,v), \{x,y\} and \langle x,y \rangle are one variable each.
const OPENS = new Set(['langle', 'lbrace', 'lbrack', 'lparen', 'lvert', 'lVert', 'lceil', 'lfloor', 'lgroup']);
const CLOSES = new Set(['rangle', 'rbrace', 'rbrack', 'rparen', 'rvert', 'rVert', 'rceil', 'rfloor', 'rgroup']);
function splitCommas(s) {
  const out = [];
  let depth = 0;
  let from = 0;
  const word = /[A-Za-z]+/y;
  for (let i = 0; i < s.length; i++) {
    let c = s[i];
    if (c === '\\') {
      word.lastIndex = i + 1;
      const w = word.exec(s);
      if (w) {
        i += w[0].length;
        c = OPENS.has(w[0]) ? '(' : CLOSES.has(w[0]) ? ')' : '';
      } else {
        i++;
        c = s[i] === '{' || s[i] === '}' ? s[i] : '';
      }
    }
    if (c === '{' || c === '(' || c === '[') depth++;
    else if (c === '}' || c === ')' || c === ']') depth--;
    else if (c === ',' && depth === 0) {
      out.push(s.slice(from, i));
      from = i + 1;
    }
  }
  out.push(s.slice(from));
  return out;
}

// \dd, \dd{x} and \dd[n]{x}.
function differential(p) {
  const n = p.optional();
  const power = n === null ? '' : `^{${n}}`;
  if (p.nextIs('{')) return `\\mathrm{d}${power}{${p.macroArg()}}`;
  return `\\mathrm{d}${power}`;
}

// \expval{A} is ⟨A⟩; \expval{A}{\psi} is ⟨ψ|A|ψ⟩.
function expectation(p) {
  const a = p.macroArg();
  if (!p.nextIs('{')) return `\\left\\langle ${a}\\right\\rangle `;
  const psi = p.macroArg();
  return `\\left\\langle ${psi}\\middle\\vert ${a}\\middle\\vert ${psi}\\right\\rangle `;
}

// firstBar makes the first bar of \set{x | x > 0} the relation \mid.
function firstBar(body) {
  let depth = 0;
  for (let j = 0; j < body.length; j++) {
    const c = body[j];
    if (c === '\\') j++;
    else if (c === '{') depth++;
    else if (c === '}') depth--;
    else if (c === '|' && depth === 0) return `${body.slice(0, j)}\\mid ${body.slice(j + 1)}`;
  }
  return body;
}

// middleBars turns the bars of \Braket{a|b} into bars that grow with it.
function middleBars(body) {
  let out = '';
  let depth = 0;
  for (let j = 0; j < body.length; j++) {
    const c = body[j];
    if (c === '\\') {
      if (depth === 0 && body.startsWith('\\vert', j) && !/[A-Za-z]/.test(body[j + 5] || '')) {
        out += '\\,\\middle\\vert\\,';
        j += 4;
      } else if (depth === 0 && body[j + 1] === '|') {
        out += '\\,\\middle\\Vert\\,';
        j++;
      } else {
        out += body.slice(j, j + 2);
        j++;
      }
      continue;
    }
    if (c === '{') depth++;
    else if (c === '}') depth--;
    out += c === '|' && depth === 0 ? '\\,\\middle\\vert\\,' : c;
  }
  return out;
}

function number(text) {
  return { kind: 'mn', text, ml: `<mn>${escapeHtml(text)}</mn>` };
}

// build draws a node whose markup depends on how it ended up being used.
function build(node) {
  switch (node.kind) {
    // A \sideset is drawn already, and has no character of its own.
    case 'bigop': return node.ch === undefined ? node.ml : mo(node.ch, node.limits === true ? ' movablelimits="false"' : '');
    case 'int': return mo(node.ch);
    case 'limop':
      // \operatorname*{argmax} is a word, not an operator.
      if (node.word !== undefined) return mrow(node.word);
      return mo(node.text, ` form="prefix" movablelimits="${node.limits === true ? 'false' : 'true'}" lspace="0em" rspace="0em"`);
    default: return node.ml;
  }
}

// join draws a list. A function name is followed by a thin space, as in
// TeX, unless what follows is an opening bracket or an operator: \sin x,
// \sin(x), \max_i a_i.
// A sign is a binary operator where TeX makes it an ordinary atom: at
// the start of a list, or after an operator, a relation, an opening
// bracket or a function name. Without this MathML gives it a binary
// operator's spaces wherever it is not first in its row: x = − 1, f( − x).
// A space between is not an atom, and passes over: x = \; -1, \! and
// \hspace{0em} too. A \rule is an atom.
// afterEmpty is a cell an alignment starts with {}, as amsmath starts its
// right-hand columns: a sign first in it is binary, &+ c.
const SIGNS = new Set(['<mo>+</mo>', '<mo>−</mo>', '<mo>±</mo>', '<mo>∓</mo>']);
const BEFORE_SIGN = new Set(['op', 'open', 'bigop', 'int', 'limop', 'fn']);
const ONLY_SPACE = /^(?:<mspace width="[^"]*"><\/mspace>|<mrow style="margin-left:[^"]*"><\/mrow>)*$/;

function join(items, afterEmpty = false) {
  let out = '';
  let before = null;
  for (let k = 0; k < items.length; k++) {
    const node = items[k];
    const ml = build(node);
    if (node.kind === 'op' && SIGNS.has(ml) && before === null && afterEmpty) {
      out += ml.replace('<mo>', '<mo form="infix">');
    } else if (node.kind === 'op' && SIGNS.has(ml)
      && (before === null || (BEFORE_SIGN.has(before.kind) && !before.fenced) || before.operator)) {
      out += ml.replace('<mo>', '<mo form="prefix" lspace="0em" rspace="0em">');
    } else {
      out += ml;
    }
    if (!ONLY_SPACE.test(ml)) before = node;
    if (node.kind === 'fn' || node.kind === 'limop') {
      const next = items[k + 1];
      if (next && next.kind !== 'open' && next.kind !== 'op' && next.kind !== 'close') out += space(0.1667);
    }
  }
  return out;
}

// table draws rows of cells as an <mtable>. Alignment is a class as well
// as the attribute: Chromium reads neither columnalign nor text-align:
// right inside a cell, only -webkit-right, which the stylesheet sets.
// Rules are borders on the cells beside them. A numbered environment, or
// a table with a \tag in it, gets a column at each side: the tag on the
// right, and on the left one as wide, so the rows stay centred.
function table(rows, { cols, display, cls, noRepeat, vlines, number: numbered, multline, border, square }, ctx) {
  const align = (c, r) => {
    if (multline && rows.length > 1) return r === 0 ? 'left' : r === rows.length - 1 ? 'right' : 'center';
    const letter = noRepeat ? (cols[c] || 'l') : cols[c % cols.length];
    return ALIGN_NAME[letter];
  };
  const hlines = rows.lines || [];
  const ruled = (vlines && vlines.length > 0) || hlines.length > 0 || border;
  const width = Math.max(...rows.map((r) => r.length), vlines ? cols.length : 0);
  // A ruled table fills every row out to the widest, so one wide row
  // and many short ones would make millions of cells from a short source.
  // The bound is per formula, not per table: a macro may make many.
  countCells(ctx, rows.length * width);
  const labelled = (keys, tag) => {
    for (const key of keys || []) {
      if (key) ctx.labels.set(key, tag ? tag.text.replace(/^\((.*)\)$/, '$1') : '');
    }
  };
  let tags;
  if (multline) {
    // A multline is one equation over several lines: one number, on the
    // last line, unless a line says \tag or \notag.
    const set = rows.find((row) => row.tag !== undefined);
    let tag = set ? set.tag : undefined;
    if (tag === undefined && numbered) {
      ctx.eqn++;
      tag = { text: `(${ctx.eqn})` };
    }
    for (const row of rows) labelled(row.labels, tag);
    tags = rows.map((_, r) => (r === rows.length - 1 ? tag || null : null));
  } else {
    tags = rows.map((row) => {
      let tag = row.tag;
      if (tag === undefined && numbered) {
        ctx.eqn++;
        tag = { text: `(${ctx.eqn})` };
      }
      labelled(row.labels, tag);
      return tag || null;
    });
  }
  const tagged = numbered || tags.some(Boolean);
  const body = rows.map((row, r) => {
    const n = ruled ? width : row.length;
    const cells = [];
    for (let c = 0; c < n; c++) {
      const a = align(c, r);
      const k = [`tex-${a}`];
      if (vlines && vlines[c]) k.push(vlines[c] === 'solid' ? 'tex-bl' : 'tex-bld');
      if (vlines && c === n - 1 && vlines[cols.length]) k.push(vlines[cols.length] === 'solid' ? 'tex-br' : 'tex-brd');
      if (hlines[r]) k.push(hlines[r] === 'solid' ? 'tex-bt' : 'tex-btd');
      if (r === rows.length - 1 && hlines[rows.length]) k.push(hlines[rows.length] === 'solid' ? 'tex-bb' : 'tex-bbd');
      if (border && r > 0 && c > 0) {
        // \bordermatrix: brackets drawn as the borders of the body.
        if (c === 1) k.push('tex-bm-l');
        if (c === n - 1) k.push('tex-bm-r');
        if (r === 1) k.push('tex-bm-top');
        if (r === rows.length - 1) k.push('tex-bm-bottom');
        if (square) k.push('tex-bm-square');
      }
      cells.push(`<mtd class="${k.join(' ')}" columnalign="${a}">${join(row[c] || [], cls === 'tex-align' && c % 2 === 1)}</mtd>`);
    }
    if (!tagged) return `<mtr>${cells.join('')}</mtr>`;
    const tag = tags[r];
    const ml = tag ? (tag.ml || `<mtext>${escapeHtml(tag.text)}</mtext>`) : '';
    return `<mtr><mtd class="tex-eqpad"></mtd>${cells.join('')}<mtd class="tex-eqno">${ml}</mtd></mtr>`;
  }).join('');
  const vars = [];
  const stretch = macroNumber(ctx, 'arraystretch');
  const colsep = macroLength(ctx, 'arraycolsep');
  if (stretch !== null) vars.push(`--tex-stretch:${stretch}`);
  if (colsep !== null) vars.push(`--tex-colsep:${colsep}em`);
  const style = vars.length ? ` style="${vars.join(';')}"` : '';
  return `<mtable${display || tagged ? ' displaystyle="true"' : ''} class="${cls}${tagged ? ' tex-numbered' : ''}"${style}>${body}</mtable>`;
}

// macroDef is what a name was defined as in this formula or this reply.
function macroDef(ctx, name) {
  const def = ctx.local.get(name) || ctx.pending.get(name) || ctx.doc.macros.get(name);
  return def && !def.fn ? def : null;
}

// What \renewcommand{\arraystretch}{1.5} set, if it set a number.
function macroNumber(ctx, name) {
  const def = macroDef(ctx, name);
  if (!def || !/^\s*\d*\.?\d+\s*$/.test(def.body)) return null;
  const v = parseFloat(def.body);
  return v > 0 && v <= 10 ? Math.round(v * 1000) / 1000 : null;
}

// What \renewcommand{\arraycolsep}{9pt} set, if it set a length.
function macroLength(ctx, name) {
  const def = macroDef(ctx, name);
  return def ? length(def.body) : null;
}

// texToMathML returns the <math> element for a formula, or null for one
// it cannot read. display is true for \[ \] and $$ $$. doc is what the
// formulas of one reply share (newTexDocument); without it the formula
// stands alone.
// stripComments takes out TeX's comments, a % to the end of its line, in
// a formula written over several lines, where a note may follow a line.
// In a formula on one line a % is drawn: \(50%\) is a percentage.
function stripComments(src) {
  if (!src.includes('%') || !src.trim().includes('\n')) return src;
  let out = '';
  for (let i = 0; i < src.length; i++) {
    const c = src[i];
    const verb = /\\verb\*?([^A-Za-z\s])/y;
    verb.lastIndex = i;
    const v = c === '\\' && verb.exec(src);
    if (v) {
      // \verb|50%| holds its % as typed.
      const end = src.indexOf(v[1], i + v[0].length);
      const to = end < 0 ? src.length : end + 1;
      out += src.slice(i, to);
      i = to - 1;
    } else if (c === '\\') {
      out += src.slice(i, i + 2);
      i++;
    } else if (c === '%') {
      const nl = src.indexOf('\n', i);
      if (nl < 0) break;
      // The comment takes its line's end, as in TeX; a space keeps a
      // control word before it apart from the next line: \alpha%\nb.
      if (endsInControlWord(out)) out += ' ';
      i = nl;
    } else {
      out += c;
    }
  }
  return out;
}

// newContext is the state of one formula as it is read.
function newContext(doc, display, labels = new Map()) {
  return {
    doc, display, local: new Map(), saves: [], pending: new Map(), colors: new Map(), labels,
    eqn: doc.eqn, expansions: 0, work: 0, read: 0, cells: 0, refs: new Set(), refText: 0, rowTag: undefined, rowLabels: [], unresolved: false,
  };
}

// texSnapshot copies what the formulas of a reply have defined so far,
// for the caller to put back. The copy is charged to the reply as copying
// text is: a reply of thousands of \gdef would otherwise be copied once
// for every formula after them. Null once the reply has spent its share.
// texAgain is the document a formula is drawn in again, on the reply's
// second pass: the reply as it was before the formula, with every label
// the reply has. The copy is charged to the reply; null once it is spent.
export function texAgain(before, doc) {
  doc.work += (before.labels.size + doc.labels.size) * COPY_WORK;
  if (doc.work > MAX_DOC_WORK) return null;
  return { ...newTexDocument(), ...before, labels: new Map([...before.labels, ...doc.labels]), work: doc.work, read: doc.read, output: doc.output };
}

export function texSnapshot(doc) {
  doc.work += (doc.macros.size + doc.labels.size) * COPY_WORK;
  if (doc.work > MAX_DOC_WORK) return null;
  return { macros: new Map(doc.macros), labels: new Map(doc.labels), eqn: doc.eqn };
}

export function texToMathML(src, display, doc = newTexDocument()) {
  if (typeof src !== 'string' || src.length > MAX_LENGTH || doc.output > MAX_DOC_OUTPUT || doc.work > MAX_DOC_WORK) return null;
  src = stripComments(src);
  let labels = new Map();
  // Twice at most: a \ref before the \label it names is drawn on the
  // second pass, with the labels the first one found.
  for (let pass = 0; pass < 2; pass++) {
    const ctx = newContext(doc, display, labels);
    let body;
    try {
      const p = new Parser(src, ctx);
      const rows = p.rows(() => false, true);
      if (p.peek()) return null;
      if (rows.length === 1 && rows[0].length === 1 && !rows[0].tag) body = join(rows[0][0]);
      else if (rows.some((r) => r.length > 1)) body = table(rows, { cols: 'rl', display: true, cls: 'tex-align' }, ctx);
      else body = table(rows, { cols: 'c', display: true, cls: 'tex-gather' }, ctx);
    } catch (e) {
      if (e instanceof TexError || e instanceof RangeError) return null;
      throw e;
    }
    if (pass === 0 && ctx.unresolved && ctx.labels.size > 0) {
      labels = new Map(ctx.labels);
      continue;
    }
    // A formula that draws nothing is shown as written, unless it is
    // there to define: \(\gdef\R{\mathbb{R}}\) is drawn as nothing.
    if (body === '' && ctx.pending.size === 0) return null;
    const ml = `<math class="tex"${display ? ' display="block"' : ''}>${body}</math>`;
    // The formula that takes the reply past its share is not drawn, and
    // spends the share: none after it is drawn either.
    doc.output += ml.length;
    if (doc.output > MAX_DOC_OUTPUT) return null;
    // The formula is drawn: what it defined for the reply now counts.
    // unresolved says it has a \ref to a label no formula so far has, so
    // the caller can draw it again once the reply's labels are known.
    doc.unresolved = ctx.unresolved;
    for (const [k, v] of ctx.pending) doc.macros.set(k, v);
    for (const [k, v] of ctx.labels) doc.labels.set(k, v);
    doc.eqn = ctx.eqn;
    return ml;
  }
  return null;
}
