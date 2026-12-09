'use strict';

// js/tex.js turns the TeX in a model's reply into MathML. It sits inside
// renderMarkdown, the one place model output becomes HTML, so besides what
// it draws these tests pin down what it never emits: a character of the
// source outside escapeHtml, an attribute value nobody checked, and an
// answer at all for a formula it cannot read (the caller then shows the
// source as written).

const test = require('node:test');
const assert = require('node:assert/strict');

const { load } = require('./harness');

let app;
test.before(async () => {
  app = await load();
});

const tex = (s, display = false) => app.texToMathML(s, display);
// The inside of the <math> element.
const body = (s, display = false) => {
  const out = tex(s, display);
  assert.ok(out !== null, `no MathML for ${s}`);
  return out.replace(/^<math[^>]*>/, '').replace(/<\/math>$/, '');
};

// Every tag the converter writes. Anything else in its output is a
// character of the source that escaped escapeHtml.
const TAGS = new Set(['math', 'mi', 'mo', 'mn', 'mrow', 'mtext', 'mspace', 'msub', 'msup', 'msubsup',
  'munder', 'mover', 'munderover', 'mfrac', 'msqrt', 'mroot', 'mstyle', 'mtable', 'mtr', 'mtd',
  'mphantom', 'mpadded', 'mmultiscripts', 'mprescripts']);
// Every attribute it writes, with what its value may be. A value that
// came from the source (a colour, a length) has been checked before it
// was written, and these patterns hold it to that.
const LENGTH = /^-?\d+(\.\d+)?em$|^0$/;
const COLOR = /^#[0-9a-f]{3}$|^#[0-9a-f]{6}$|^[A-Za-z]{1,20}$/;
const STYLE = /^(margin-left:-\d+(\.\d+)?em|padding-(top|bottom):\d+(\.\d+)?em|border-color:(#[0-9a-f]{3}|#[0-9a-f]{6}|[A-Za-z]{1,20})|(--tex-stretch:\d+(\.\d+)?)?;?(--tex-colsep:\d+(\.\d+)?em)?)$/;
const ATTRS = {
  class: /^[a-z -]+$/, display: /^block$/, mathvariant: /^normal$/, stretchy: /^(true|false)$/,
  lspace: LENGTH, rspace: LENGTH, form: /^(prefix|infix|postfix)$/, movablelimits: /^(true|false)$/,
  fence: /^true$/, symmetric: /^true$/, minsize: LENGTH, maxsize: LENGTH, linethickness: LENGTH,
  displaystyle: /^(true|false)$/, scriptlevel: /^[0-2]$/, mathcolor: COLOR, mathbackground: COLOR,
  width: LENGTH, height: LENGTH, depth: LENGTH, voffset: LENGTH, accent: /^true$/, accentunder: /^true$/,
  columnalign: /^(left|center|right)$/, mathsize: /^\d+(\.\d+)?em$/, largeop: /^false$/, style: STYLE,
};
function assertWellFormed(out, src) {
  const tags = out.match(/<[^>]*>/g) || [];
  for (const tag of tags) {
    const m = /^<\/?([a-z]+)((?:\s+[a-z]+="[^"<>]*")*)\s*>$/.exec(tag);
    assert.ok(m, `malformed tag ${tag} for ${JSON.stringify(src)}`);
    assert.ok(TAGS.has(m[1]), `unexpected element ${m[1]} for ${JSON.stringify(src)}`);
    for (const a of m[2].matchAll(/([a-z]+)="([^"]*)"/g)) {
      assert.ok(Object.hasOwn(ATTRS, a[1]), `unexpected attribute ${a[1]} for ${JSON.stringify(src)}`);
      assert.match(a[2], ATTRS[a[1]], `attribute ${a[1]}="${a[2]}" for ${JSON.stringify(src)}`);
    }
  }
  // No raw angle bracket, quote or ampersand outside the tags.
  const text = out.replace(/<[^>]*>/g, '');
  assert.ok(!/[<>"]|&(?!(?:amp|lt|gt|quot|#39);)/.test(text), `unescaped text in ${out} for ${JSON.stringify(src)}`);
}

test('the formulas from the reported reply are drawn', () => {
  assert.equal(body('\\sum_{i=1}^{n} i = \\frac{n(n+1)}{2}', true),
    '<munderover><mo>∑</mo><mrow><mi>i</mi><mo>=</mo><mn>1</mn></mrow><mrow><mi>n</mi></mrow></munderover>'
    + '<mi>i</mi><mo>=</mo><mfrac><mrow><mi>n</mi><mo stretchy="false">(</mo><mi>n</mi><mo>+</mo><mn>1</mn>'
    + '<mo stretchy="false">)</mo></mrow><mrow><mn>2</mn></mrow></mfrac>');
  assert.equal(tex('n = 100'), '<math class="tex"><mi>n</mi><mo>=</mo><mn>100</mn></math>');
  assert.match(tex('1 + 2 + \\cdots + 100 = \\frac{100 \\times 101}{2} = \\boxed{5050}', true),
    /^<math class="tex" display="block">.*<mi>⋯<\/mi>.*<mo>×<\/mo>.*<mrow class="tex-boxed"><mrow><mn>5050<\/mn><\/mrow><\/mrow><\/math>$/);
  const aligned = body('\\begin{aligned} 1 + 10{,}000 &= 10{,}001\\\\ &\\ \\vdots\\\\ 5{,}000 + 5{,}001 &= 10{,}001 \\end{aligned}', true);
  assert.match(aligned, /^<mtable displaystyle="true" class="tex-align">/);
  assert.equal((aligned.match(/<mtr>/g) || []).length, 3);
  assert.match(aligned, /<mtd class="tex-right" columnalign="right"><mn>1<\/mn><mo>\+<\/mo><mn>10,000<\/mn><\/mtd><mtd class="tex-left" columnalign="left"><mo>=<\/mo><mn>10,001<\/mn><\/mtd>/);
});

// 10{,}000 is TeX for a comma that is part of the number. A bare comma
// is punctuation, with its space after it.
test('a braced comma or period joins the digits around it into one number', () => {
  assert.equal(body('5{,}000{,}000'), '<mn>5,000,000</mn>');
  assert.equal(body('3{.}14'), '<mn>3.14</mn>');
  assert.equal(body('3.14'), '<mn>3.14</mn>');
  assert.equal(body('1,000'), '<mn>1</mn><mo>,</mo><mn>000</mn>');
  assert.equal(body('a{,}b'), '<mi>a</mi><mo lspace="0em" rspace="0em">,</mo><mi>b</mi>');
});

// x^23 is x squared followed by 3, as in TeX; a group is read whole.
test('a script or an argument without braces is one token', () => {
  assert.equal(body('x^23'), '<msup><mi>x</mi><mn>2</mn></msup><mn>3</mn>');
  assert.equal(body('x^{23}'), '<msup><mi>x</mi><mrow><mn>23</mn></mrow></msup>');
  assert.equal(body('\\frac12'), '<mfrac><mn>1</mn><mn>2</mn></mfrac>');
  assert.equal(body('\\frac{10}{3}'), '<mfrac><mrow><mn>10</mn></mrow><mrow><mn>3</mn></mrow></mfrac>');
  assert.equal(body('x_i^2'), '<msubsup><mi>x</mi><mi>i</mi><mn>2</mn></msubsup>');
  assert.equal(body('x^2_i'), '<msubsup><mi>x</mi><mi>i</mi><mn>2</mn></msubsup>');
  assert.equal(body('{}^{14}C'), '<msup><mrow></mrow><mrow><mn>14</mn></mrow></msup><mi>C</mi>');
});

test('primes are superscripts, and join a superscript written after them', () => {
  assert.equal(body("f'(x)"), '<msup><mi>f</mi><mrow><mo>′</mo></mrow></msup><mo stretchy="false">(</mo><mi>x</mi><mo stretchy="false">)</mo>');
  assert.equal(body("f''"), '<msup><mi>f</mi><mrow><mo>′</mo><mo>′</mo></mrow></msup>');
  assert.equal(body("f'^2"), '<msup><mi>f</mi><mrow><mo>′</mo><mn>2</mn></mrow></msup>');
});

// The browser moves limits under and over to the side when the formula is
// inline (movablelimits); an integral keeps them beside unless \limits.
test('big operators take their limits below and above, integrals beside', () => {
  assert.match(body('\\sum_{i=1}^n'), /^<munderover><mo>∑<\/mo>/);
  assert.match(body('\\prod_i'), /^<munder><mo>∏<\/mo>/);
  assert.match(body('\\int_0^1'), /^<msubsup><mo>∫<\/mo><mn>0<\/mn><mn>1<\/mn><\/msubsup>$/);
  assert.match(body('\\int\\limits_0^1'), /^<munderover><mo>∫<\/mo>/);
  assert.match(body('\\sum\\limits_i'), /^<munder><mo movablelimits="false">∑<\/mo>/);
  assert.match(body('\\sum\\nolimits_i'), /^<msub><mo>∑<\/mo>/);
  assert.match(body('\\lim_{x \\to 0}'), /^<munder><mo form="prefix" movablelimits="true" lspace="0em" rspace="0em">lim<\/mo>/);
  assert.match(body('\\max_i a_i'), /^<munder><mo[^>]*>max<\/mo><mi>i<\/mi><\/munder><mspace width="0.1667em"><\/mspace><msub>/);
  // A sum typed as the character is still a sum.
  assert.match(body('∑_{k}'), /^<munder><mo>∑<\/mo>/);
});

test('a function name is upright and spaced from what it applies to', () => {
  assert.equal(body('\\sin x'), '<mi>sin</mi><mspace width="0.1667em"></mspace><mi>x</mi>');
  assert.equal(body('\\sin(x)'), '<mi>sin</mi><mo stretchy="false">(</mo><mi>x</mi><mo stretchy="false">)</mo>');
  assert.equal(body('\\sin^2 x'), '<msup><mi>sin</mi><mn>2</mn></msup><mspace width="0.1667em"></mspace><mi>x</mi>');
  assert.equal(body('\\log_2 n'), '<msub><mi>log</mi><mn>2</mn></msub><mspace width="0.1667em"></mspace><mi>n</mi>');
  assert.equal(body('\\sin\\left(x\\right)'), '<mi>sin</mi><mrow><mo fence="true" form="prefix" stretchy="true">(</mo><mi>x</mi><mo fence="true" form="postfix" stretchy="true">)</mo></mrow>');
  assert.equal(body('\\operatorname{rank} A'), '<mrow><mi>rank</mi></mrow><mspace width="0.1667em"></mspace><mi>A</mi>');
  // A word of letters is an operator, as \lim is: the browser puts its
  // limits under in a display and beside elsewhere, \displaystyle and
  // fractions included. A word it cannot move keeps the rule by hand.
  const argmax = '<munder><mo form="prefix" movablelimits="true" lspace="0em" rspace="0em">argmax</mo><mi>x</mi></munder>';
  assert.ok(body('\\operatorname*{argmax}_x f').startsWith(argmax));
  assert.ok(body('\\operatorname*{argmax}_x f', true).startsWith(argmax));
  assert.match(body('\\operatorname*{arg\\,max}_x'), /<mo [^>]*>arg\u2009max<\/mo>/);
  assert.match(body('\\mathop{\\star}_a^b'), /^<munderover><mo [^>]*movablelimits="true"[^>]*>⋆<\/mo>/);
  assert.match(body('\\operatorname*{\\overline{x}}_a'), /^<msub>/);
  assert.match(body('\\operatorname*{\\overline{x}}_a', true), /^<munder>/);
});

test('\\left and \\right stretch, \\middle between them, and . is no delimiter', () => {
  assert.equal(body('\\left\\{ x \\middle| y \\right.'),
    '<mrow><mo fence="true" form="prefix" stretchy="true">{</mo><mi>x</mi><mo fence="true" form="infix" stretchy="true" lspace="0.05em" rspace="0.05em">|</mo><mi>y</mi></mrow>');
  assert.match(body('\\left\\langle a \\right\\rangle'), /⟨.*⟩/);
  assert.match(body('\\bigl( x \\bigr)'), /<mo form="prefix" stretchy="true" symmetric="true" minsize="1.2em" maxsize="1.2em">\(<\/mo>/);
  assert.match(body('\\Bigg|'), /minsize="2.47em"/);
});

test('fractions, roots, binomials and their display forms', () => {
  assert.equal(body('\\sqrt{x}'), '<msqrt><mrow><mi>x</mi></mrow></msqrt>');
  assert.equal(body('\\sqrt[3]{8}'), '<mroot><mrow><mn>8</mn></mrow><mrow><mn>3</mn></mrow></mroot>');
  assert.equal(body('\\binom{n}{k}'), '<mrow><mo>(</mo><mfrac linethickness="0"><mrow><mi>n</mi></mrow><mrow><mi>k</mi></mrow></mfrac><mo>)</mo></mrow>');
  assert.match(body('\\dfrac{a}{b}'), /^<mstyle displaystyle="true" scriptlevel="0"><mfrac>/);
  assert.match(body('\\tfrac{a}{b}'), /^<mstyle displaystyle="false" scriptlevel="0"><mfrac>/);
});

test('letters, Greek and the font commands', () => {
  assert.equal(body('\\alpha \\epsilon \\varepsilon \\phi \\varphi'), '<mi>α</mi><mi>ϵ</mi><mi>ε</mi><mi>ϕ</mi><mi>φ</mi>');
  // TeX's capital Greek is upright; a lone <mi> would be italic.
  assert.equal(body('\\Gamma'), '<mi mathvariant="normal">Γ</mi>');
  assert.equal(body('\\mathbb{R}'), '<mrow><mi>ℝ</mi></mrow>');
  assert.equal(body('\\mathbb R'), '<mi>ℝ</mi>');
  assert.equal(body('\\mathbf{x}'), '<mrow><mi>𝐱</mi></mrow>');
  assert.equal(body('\\mathbf{10}'), '<mrow><mn>𝟏𝟎</mn></mrow>');
  assert.equal(body('\\mathcal{L}'), '<mrow><mi>ℒ</mi></mrow>');
  assert.equal(body('\\mathfrak{g}'), '<mrow><mi>𝔤</mi></mrow>');
  assert.equal(body('\\boldsymbol{\\alpha}'), '<mrow><mi>𝜶</mi></mrow>');
  // Capital Greek is upright in TeX, so \\boldsymbol makes it bold upright.
  assert.equal(body('\\boldsymbol{\\Omega}'), '<mrow><mi>𝛀</mi></mrow>');
  assert.equal(body('\\mathrm{d}x'), '<mrow><mi mathvariant="normal">d</mi></mrow><mi>x</mi>');
  assert.equal(body('\\mathrm{max}'), '<mrow><mi>max</mi></mrow>');
  assert.equal(body('\\nabla'), '<mi mathvariant="normal">∇</mi>');
});

test('text keeps its spaces and its own escapes, and holds maths of its own', () => {
  assert.equal(body('\\text{ if } x'), '<mtext>\u00a0if\u00a0</mtext><mi>x</mi>');
  assert.equal(body('\\text{50\\% off}'), '<mtext>50% off</mtext>');
  assert.equal(body('\\text{for $x>0$}'), '<mrow><mtext>for\u00a0</mtext><mrow><mi>x</mi><mo>&gt;</mo><mn>0</mn></mrow></mrow>');
  assert.equal(body('\\text{a \\textbf{b} c}'), '<mrow><mtext>a\u00a0</mtext><mtext class="tex-bf">b</mtext><mtext>\u00a0c</mtext></mrow>');
  assert.equal(body('x_{\\text{max}}'), '<msub><mi>x</mi><mrow><mtext>max</mtext></mrow></msub>');
});

test('accents, braces, boxes and labelled arrows', () => {
  assert.equal(body('\\hat{x}'), '<mover accent="true"><mrow><mrow><mi>x</mi></mrow></mrow><mo stretchy="false">^</mo></mover>');
  assert.match(body('\\vec v'), /^<mover accent="true"><mrow><mi>v<\/mi><\/mrow><mo stretchy="false">→<\/mo><\/mover>$/);
  assert.match(body('\\widehat{AB}'), /<mo stretchy="true">\^<\/mo>/);
  assert.equal(body('\\overline{AB}'), '<mrow class="tex-overline"><mrow><mi>A</mi><mi>B</mi></mrow></mrow>');
  assert.match(body('\\underbrace{1+\\cdots+1}_{n}'), /^<munder><munder><mrow>.*<\/mrow><mo stretchy="true">⏟<\/mo><\/munder><mrow><mi>n<\/mi><\/mrow><\/munder>$/);
  assert.match(body('\\overbrace{a+b}^{2}'), /^<mover><mover>.*⏞.*<\/mover><mrow><mn>2<\/mn><\/mrow><\/mover>$/);
  assert.match(body('a \\xrightarrow{f} b'), /<mover><mo stretchy="true">→<\/mo><mrow class="tex-xlabel"><mrow><mi>f<\/mi><\/mrow><\/mrow><\/mover>/);
  assert.match(body('a \\xrightarrow[g]{f} b'), /<munderover><mo stretchy="true">→<\/mo><mrow class="tex-xlabel"><mi>g<\/mi><\/mrow>/);
  assert.equal(body('\\fbox{done}'), '<mrow class="tex-boxed"><mtext>done</mtext></mrow>');
  assert.equal(body('a \\overset{!}{=} b'), '<mi>a</mi><mover><mrow><mo>=</mo></mrow><mrow><mo>!</mo></mrow></mover><mi>b</mi>');
});

test('\\not before a relation is the negated relation', () => {
  assert.equal(body('a \\not= b'), '<mi>a</mi><mo>≠</mo><mi>b</mi>');
  assert.equal(body('a \\not\\in B'), '<mi>a</mi><mo>∉</mo><mi>B</mi>');
  assert.equal(body('a \\not\\models b'), '<mi>a</mi><mo>⊨\u0338</mo><mi>b</mi>');
  // Temml puts the stroke through whatever follows, a letter included.
  assert.equal(body('\\not x'), '<mi>x\u0338</mi>');
});

test('environments are tables with their own fences and alignment', () => {
  const cases = body('f(x) = \\begin{cases} x^2 & \\text{if } x \\ge 0 \\\\ -x & \\text{otherwise} \\end{cases}');
  assert.match(cases, /<mrow><mo fence="true" form="prefix" stretchy="true">\{<\/mo><mtable class="tex-cases">/);
  assert.match(cases, /<mtd class="tex-left" columnalign="left"><mo form="prefix" lspace="0em" rspace="0em">−<\/mo><mi>x<\/mi><\/mtd>/);
  assert.match(body('\\begin{pmatrix} 1 & 2 \\\\ 3 & 4 \\end{pmatrix}'),
    /^<mrow><mo fence="true" form="prefix" stretchy="true">\(<\/mo><mtable class="tex-matrix"><mtr><mtd class="tex-center" columnalign="center"><mn>1<\/mn><\/mtd>/);
  assert.match(body('\\begin{bmatrix} a \\end{bmatrix}'), /\[.*\]/);
  assert.match(body('\\begin{vmatrix} a \\end{vmatrix}'), /\|.*\|/);
  const arr = body('\\begin{array}{l|r} a & b \\\\ \\hline c & d \\end{array}');
  assert.match(arr, /<mtd class="tex-left" columnalign="left"><mi>a<\/mi><\/mtd><mtd class="tex-right tex-bl" columnalign="right"><mi>b<\/mi><\/mtd>/);
  assert.match(arr, /<mtd class="tex-left tex-bt" columnalign="left"><mi>c<\/mi><\/mtd>/);
  // A paragraph column is a text column, set left; one it cannot read is
  // a formula it cannot read.
  assert.match(body('\\begin{array}{p{2cm}} a \\end{array}'), /<mtd class="tex-left" columnalign="left"><mi>a<\/mi><\/mtd>/);
  assert.equal(tex('\\begin{array}{q} a \\end{array}'), null);
  // A final \\ makes no empty row; \\[4pt] is spacing.
  assert.equal((body('\\begin{aligned} a &= b \\\\[4pt] c &= d \\\\ \\end{aligned}').match(/<mtr>/g) || []).length, 2);
  assert.match(body('\\begin{align*} a &= b \\end{align*}', true), /^<mtable displaystyle="true" class="tex-align">/);
  assert.match(body('\\begin{eqnarray} a &=& b \\end{eqnarray}'), /tex-right.*tex-center.*tex-left/);
  assert.match(body('\\sum_{\\substack{i<n \\\\ i \\ne 0}} i'), /<munder><mo>∑<\/mo><mrow><mtable class="tex-matrix tex-small">/);
});

// Models write an aligned block without the environment around it.
test('& and \\\\ at the top level are read as an aligned or a gathered block', () => {
  assert.match(body('a &= b \\\\ &= c', true), /^<mtable displaystyle="true" class="tex-align"><mtr><mtd class="tex-right"/);
  assert.match(body('a = b \\\\ c = d', true), /^<mtable displaystyle="true" class="tex-gather"><mtr><mtd class="tex-center"/);
});

test('spacing, styles, colours and lengths', () => {
  // MathML Core has no negative <mspace>: a negative space is a negative
  // margin, as Temml draws it.
  assert.equal(body('a\\,b\\quad c\\!d'), '<mi>a</mi><mspace width="0.1667em"></mspace><mi>b</mi><mspace width="1em"></mspace><mi>c</mi><mrow style="margin-left:-0.1667em"></mrow><mi>d</mi>');
  assert.equal(body('a~b'), '<mi>a</mi><mtext>\u00a0</mtext><mi>b</mi>');
  assert.equal(body('a\\hspace{2em}b'), '<mi>a</mi><mspace width="2em"></mspace><mi>b</mi>');
  assert.equal(body('a\\kern3mu b'), '<mi>a</mi><mspace width="0.1667em"></mspace><mi>b</mi>');
  assert.equal(body('a\\hspace{-1em}b'), '<mi>a</mi><mrow style="margin-left:-1em"></mrow><mi>b</mi>');
  assert.equal(body('{\\displaystyle \\frac{a}{b}}'), '<mrow><mstyle displaystyle="true" scriptlevel="0"><mfrac><mrow><mi>a</mi></mrow><mrow><mi>b</mi></mrow></mfrac></mstyle></mrow>');
  // A name xcolor knows is its value there; another is a CSS name.
  assert.equal(body('{\\color{red} x} y'), '<mrow><mstyle mathcolor="#ff0000"><mi>x</mi></mstyle></mrow><mi>y</mi>');
  assert.equal(body('{\\color{teal} x}'), '<mrow><mstyle mathcolor="#007f7f"><mi>x</mi></mstyle></mrow>');
  assert.equal(body('\\textcolor{#0a0}{x}'), '<mstyle mathcolor="#0a0"><mrow><mi>x</mi></mrow></mstyle>');
  // One child, so it stays whole as a script or a fraction's part.
  assert.equal(body('x \\pmod{n}'), '<mi>x</mi><mrow><mspace width="1em"></mspace><mo>(</mo><mi>mod</mi><mspace width="0.3333em"></mspace><mrow><mi>n</mi></mrow><mo>)</mo></mrow>');
  // A tag goes in a column of its own at the right, with one as wide at
  // the left so the formula stays centred.
  assert.equal(body('a \\tag{1}'), '<mtable displaystyle="true" class="tex-gather tex-numbered"><mtr><mtd class="tex-eqpad"></mtd>'
    + '<mtd class="tex-center" columnalign="center"><mi>a</mi></mtd><mtd class="tex-eqno"><mtext>(1)</mtext></mtd></mtr></mtable>');
  assert.equal(body('a \\label{eq:x} \\nonumber'), '<mi>a</mi>');
});

// The two attribute values that come from the source are checked before
// they are written; anything else is dropped, not escaped into place.
test('a colour or a length that is not one is dropped', () => {
  assert.equal(body('{\\color{red" onmouseover="alert(1)} x}'), '<mrow><mrow><mi>x</mi></mrow></mrow>');
  assert.equal(body('\\textcolor{url(javascript:x)}{y}'), '<mrow><mi>y</mi></mrow>');
  assert.equal(body('a\\hspace{1em" x="y}b'), '<mi>a</mi><mi>b</mi>');
});

test('a command it does not know is shown by name and the rest is drawn', () => {
  assert.equal(body('\\frac{a}{b} + \\foo{x}'),
    '<mfrac><mrow><mi>a</mi></mrow><mrow><mi>b</mi></mrow></mfrac><mo>+</mo><mtext class="tex-unknown">\\foo</mtext><mrow><mi>x</mi></mrow>');
  assert.equal(body('\\text{\\weird}'), '<mtext class="tex-unknown">\\weird</mtext>');
});

// null is "show the source": what it cannot read, it does not guess at.
test('a formula it cannot read gives null', () => {
  for (const s of [
    '', '   ', '\\label{x}', '\\frac{a}{b', 'a}', '{a', '\\left( x', '\\right)', 'x \\middle| y',
    '\\begin{foo} x \\end{foo}', '\\begin{aligned} x \\end{cases}', '\\begin{aligned} x', '\\end{aligned}',
    'x^', 'x_', 'x^^2', 'x^2^3', 'x_1_2', '\\frac{a}', '\\sqrt', '{a \\\\ b}', '\\left( a & b \\right)',
    'a\\', '\\left\\foo x \\right)', '\\text{a', '\\text{$x}', 'a\u0000b', 'a\u0004b',
  ]) {
    assert.equal(tex(s), null, JSON.stringify(s));
  }
});

test('the input is bounded in length and in nesting', () => {
  assert.equal(tex('x'.repeat(9000)), null);
  assert.equal(tex('{'.repeat(80) + 'x' + '}'.repeat(80)), null);
  assert.equal(tex('\\sqrt{'.repeat(80) + 'x' + '}'.repeat(80)), null);
  assert.equal(tex('\\text{' + '\\textbf{'.repeat(80) + 'x' + '}'.repeat(81)), null);
  assert.ok(tex('{'.repeat(10) + 'x' + '}'.repeat(10)));
});

test('every character of the source is escaped, and nothing else is written', () => {
  const nasty = [
    'a < b', 'a > b', 'a \\& b', '\\text{<img src=x onerror=alert(1)>}', '\\text{"q" & \'s\'}',
    '\\mathrm{<b>}', '\\operatorname{<x>}', 'x^{"}', '\\foo<bar>', '\\left< a \\right>', '"',
    '\\begin{array}{c} <script> \\end{array}', '\\text{&amp;}', '\\color{#fff}<', '\\tag{<1>}',
    '\\xrightarrow[<]{>} b', '\\sqrt[<]{>}', '\\overset{<}{>}', '\\text{$<$}', '\\not<',
  ];
  for (const s of nasty) {
    const out = tex(s, true);
    if (out !== null) assertWellFormed(out, s);
  }
  assert.match(tex('a < b'), /<mo>&lt;<\/mo>/);
  assert.match(tex('\\text{<img src=x>}'), /<mtext>&lt;img\u00a0src=x&gt;<\/mtext>|<mtext>&lt;img src=x&gt;<\/mtext>/);
});

// Each of the formulas above, and a sweep of every command the tables,
// the macros and the parser know, and every environment, comes out well
// formed.
test('every known command and environment comes out well formed', () => {
  const fs = require('node:fs');
  const path = require('node:path');
  const read = (f) => fs.readFileSync(path.join(__dirname, '../../internal/daemon/static/js', f), 'utf8');
  const symbols = read('tex-symbols.js');
  const macros = read('tex-macros.js');
  const parser = read('tex.js');
  const names = new Set();
  for (const m of symbols.matchAll(/([A-Za-z@]+)'?: \[?'/g)) names.add(m[1]);
  for (const m of symbols.matchAll(/'([a-z ]+)'\.split/g)) for (const n of m[1].split(' ')) names.add(n);
  for (const m of macros.matchAll(/^\s*'?([A-Za-z@]+)'?: \[\d/gm)) names.add(m[1]);
  for (const m of parser.matchAll(/case '([A-Za-z@]+)'/g)) names.add(m[1]);
  for (const m of parser.matchAll(/^ {2}'?([A-Za-z@]+)'?: (?:\(p\)|[a-z]+,)/gm)) names.add(m[1]);
  assert.ok(names.size > 1000, `only ${names.size} names found`);
  for (const name of names) {
    for (const s of [`\\${name}`, `\\${name}{x}`, `\\${name}{x}{y}`, `a \\${name}_1^2 b`, `\\${name}[2]{x}{y}{z}`]) {
      const out = tex(s, true);
      if (out !== null) assertWellFormed(out, s);
    }
  }
  const envs = [...parser.matchAll(/^ {2}'?([A-Za-z]+\*?)'?: \{ (?:cols|spec)/gm)].map((m) => m[1]);
  assert.ok(envs.length > 30, `only ${envs.length} environments found`);
  for (const env of envs) {
    const arg = /array|alignat|alignedat/.test(env) ? '{c|c}' : '';
    const out = tex(`\\begin{${env}}${arg} a & b \\\\ \\hline c & d \\tag{1} \\end{${env}}`, true);
    assert.ok(out !== null, `no MathML for ${env}`);
    assertWellFormed(out, env);
  }
});
