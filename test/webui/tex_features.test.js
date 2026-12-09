'use strict';

// What js/tex.js reads beyond symbols and layout: macros and their
// bounds, the formulas of one reply as one document (numbers, labels,
// \gdef), infix fractions, sizes, colours, annotations, rules in arrays,
// commutative diagrams, the physics and braket commands, mhchem, and the
// commands Temml leaves to a trusted page. test/webui/tex.test.js has the
// rest, and the check that everything written is well formed.

const test = require('node:test');
const assert = require('node:assert/strict');

const { load } = require('./harness');

let app;
test.before(async () => {
  app = await load();
});

const tex = (s, display = false, doc) => app.texToMathML(s, display, doc);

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
const body = (s, display = false, doc) => {
  const out = tex(s, display, doc);
  assert.ok(out !== null, `no MathML for ${s}`);
  return out.replace(/^<math[^>]*>/, '').replace(/<\/math>$/, '');
};

test('\\def, \\newcommand and \\let define macros for the rest of the formula', () => {
  assert.equal(body('\\def\\sq#1{#1^2} \\sq{y}'), body('y^2'));
  assert.equal(body('\\newcommand{\\pair}[2]{(#1,#2)} \\pair{a}{b}'), body('(a,b)'));
  // An optional first argument, with its default.
  assert.equal(body('\\newcommand{\\v}[2][x]{#1_#2} \\v{1} \\v[y]{2}'), body('x_1 y_2'));
  assert.equal(body('\\renewcommand{\\vec}[1]{\\mathbf{#1}} \\vec{v}'), body('\\mathbf{v}'));
  assert.equal(body('\\let\\originalfrac\\frac \\originalfrac{a}{b}'), body('\\frac{a}{b}'));
  // A delimited parameter runs to its delimiter.
  assert.equal(body('\\def\\pt#1,#2.{(#1;#2)} \\pt a,b.'), body('(a;b)'));
  // \edef expands its body when it is defined.
  assert.equal(body('\\def\\a{x}\\edef\\b{\\a\\a}\\def\\a{y}\\b'), body('xx'));
  // A control word and the letter after a macro stay apart: \alpha b.
  assert.equal(body('\\def\\g{\\alpha}\\g b'), body('\\alpha b'));
  // \providecommand does not replace what exists.
  assert.equal(body('\\providecommand{\\alpha}{z}\\alpha'), body('\\alpha'));
});

test('a macro that does not end, or grows without bound, gives null', () => {
  assert.equal(tex('\\def\\a{\\a}\\a'), null);
  assert.equal(tex('\\def\\a{x\\a}\\a'), null);
  assert.equal(tex('\\def\\a{\\b\\b}\\def\\b{\\c\\c}\\def\\c{\\d\\d}\\def\\d{\\e\\e}\\def\\e{\\f\\f}\\def\\f{\\g\\g}\\def\\g{\\h\\h}\\def\\h{\\i\\i}\\def\\i{\\j\\j}\\def\\j{\\k\\k}\\def\\k{xxxxxxxxxxxxxxxxxxxx}\\a'), null);
  assert.equal(tex('\\newcommand{\\f}[1]{\\f{#1#1}}\\f{x}'), null);
  // And a reply whose formulas copy too much between them stops drawing
  // them, rather than copying on.
  const doc = app.newTexDocument();
  const heavy = `\\def\\a{${'x'.repeat(500)}}${'\\a'.repeat(30)}`;
  let drawn = 0;
  for (let i = 0; i < 500; i++) if (tex(heavy, false, doc) !== null) drawn++;
  assert.ok(drawn > 0 && drawn < 500, `drew ${drawn} of 500`);
  // Once the reply has spent its share of copying, a formula without a
  // macro is not drawn either. Spaces copy and draw nothing.
  const spent = app.newTexDocument();
  const light = `\\def\\a{}${'\\a'.repeat(900)}${' '.repeat(6000)}y`;
  let n = 0;
  while (tex(light, false, spent) !== null && n < 100) n++;
  assert.ok(n > 0 && n < 100, `drew ${n}`);
  assert.equal(tex('x', false, spent), null);
});

test('the formulas of one reply share \\gdef macros, numbers and labels; \\def stays in its formula', () => {
  const doc = app.newTexDocument();
  assert.ok(tex('\\gdef\\R{\\mathbb{R}} \\def\\loc{q} \\R', false, doc));
  assert.equal(body('\\R', false, doc), body('\\mathbb{R}'));
  assert.match(body('\\loc', false, doc), /tex-unknown/);
  // A formula that is not drawn defines nothing.
  assert.equal(tex('\\gdef\\bad{y} \\frac{', false, doc), null);
  assert.match(body('\\bad', false, doc), /tex-unknown/);
  // Numbers run on through the reply, and \ref finds a label in an
  // earlier formula.
  assert.match(body('\\begin{equation} a \\label{first} \\end{equation}', true, doc), /<mtext>\(1\)<\/mtext>/);
  assert.match(body('\\begin{align} b \\\\ c \\notag \\\\ d \\end{align}', true, doc), /\(2\).*\(3\)/);
  assert.equal((body('\\begin{align} b \\\\ c \\notag \\\\ d \\end{align}', true, app.newTexDocument()).match(/tex-eqno"><mtext>/g) || []).length, 2);
  assert.match(body('\\eqref{first}', false, doc), /<mtext>\(1\)<\/mtext>/);
  assert.match(body('\\ref{first}', false, doc), /<mtext>1<\/mtext>/);
  assert.match(body('\\ref{nowhere}', false, doc), /<mtext>\?\?<\/mtext>/);
});

test('\\tag, \\notag and \\label, and a \\ref before its \\label in one formula', () => {
  assert.match(body('x \\tag{A}'), /<mtd class="tex-eqno"><mtext>\(A\)<\/mtext><\/mtd>/);
  assert.match(body('x \\tag*{B}'), /<mtd class="tex-eqno"><mtext>B<\/mtext><\/mtd>/);
  assert.doesNotMatch(body('\\begin{equation} x \\notag \\end{equation}'), /<mtext>\(1\)/);
  assert.match(body('\\eqref{e} = \\begin{gather} y \\label{e} \\end{gather}'), /<mtext>\(1\)<\/mtext>.*<mtext>\(1\)<\/mtext>/);
  // A multline is one equation: one number, on its last line.
  const ml = body('\\begin{multline} a \\\\ b \\\\ c \\end{multline}', true);
  assert.equal((ml.match(/<mtext>\(1\)<\/mtext>/g) || []).length, 1);
  assert.match(ml, /<mtd class="tex-eqno"><mtext>\(1\)<\/mtext><\/mtd><\/mtr><\/mtable>$/);
});

test('\\over and its kin split the group they are in', () => {
  assert.equal(body('{a \\over b}'), '<mrow><mfrac><mrow><mi>a</mi></mrow><mrow><mi>b</mi></mrow></mfrac></mrow>');
  assert.match(body('{n \\choose k}'), /\(.*<mfrac linethickness="0">.*\)/);
  assert.match(body('{a \\atop b}'), /<mfrac linethickness="0">/);
  assert.match(body('{a \\above 2pt b}'), /<mfrac linethickness="0.2em">/);
  assert.match(body('{a \\above{2pt} b}'), /<mfrac linethickness="0.2em">/);
});

test('sizes, styles, colours in a model, and the colours Temml names', () => {
  assert.equal(body('\\large x'), '<mstyle mathsize="1.2em"><mi>x</mi></mstyle>');
  assert.match(body('\\scriptstyle x'), /<mstyle displaystyle="false" scriptlevel="1">/);
  assert.match(body('\\color[RGB]{255,128,0} x'), /mathcolor="#ff8000"/);
  assert.match(body('\\color[rgb]{0,0.5,1} x'), /mathcolor="#0080ff"/);
  assert.match(body('\\color[HTML]{3366CC} x'), /mathcolor="#3366cc"/);
  assert.match(body('\\color[gray]{0.5} x'), /mathcolor="#808080"/);
  assert.match(body('\\color[cmyk]{0,1,1,0} x'), /mathcolor="#ff0000"/);
  assert.match(body('\\definecolor{mine}{RGB}{1,2,3} \\textcolor{mine}{x}'), /mathcolor="#010203"/);
  assert.match(body('\\textcolor{Periwinkle}{x}'), /mathcolor="#[0-9a-f]{6}"/);
  // A colour that is not one is no colour, not a broken attribute.
  assert.doesNotMatch(body('\\color[RGB]{300,0,0} x'), /mathcolor/);
  assert.doesNotMatch(body('\\color[rgb]{1,0,"} x'), /mathcolor/);
  assert.equal(tex('\\definecolor{x"y}{RGB}{1,2,3}'), null);
});

test('annotations: cancel, boxes, rules and the rest', () => {
  assert.match(body('\\cancel{5}'), /^<mrow class="tex-cancel">/);
  assert.match(body('\\bcancel{5}'), /^<mrow class="tex-bcancel">/);
  assert.match(body('\\xcancel{5}'), /^<mrow class="tex-xcancel">/);
  assert.match(body('\\cancelto{0}{x}'), /^<msup><mrow class="tex-cancelto">.*<mn>0<\/mn>/);
  assert.match(body('\\colorbox{yellow}{hi}'), /^<mrow class="tex-colorbox" mathbackground="#ffff00"><mtext>hi<\/mtext><\/mrow>$/);
  assert.match(body('\\fcolorbox{red}{blue}{hi}'), /mathbackground="#0000ff" style="border-color:#ff0000"/);
  // The frame colour is checked before it reaches the style attribute.
  assert.doesNotMatch(body('\\fcolorbox{red;background:url(x)}{blue}{hi}'), /style=/);
  assert.match(body('\\rule{1em}{2pt}'), /^<mspace class="tex-rule" width="1em" height="0.2em"><\/mspace>$/);
  assert.match(body('\\phase{x}'), /tex-phase/);
  assert.match(body('\\longdiv{12}'), /tex-longdiv/);
  assert.match(body('\\sout{x}'), /<mtext class="tex-sout">x<\/mtext>/);
});

test('rules in an array, and \\arraystretch and \\arraycolsep', () => {
  const arr = body('\\begin{array}{|c:c|} a & b \\\\ \\hline c & d \\\\ \\hdashline \\end{array}');
  assert.match(arr, /<mtd class="tex-center tex-bl" columnalign="center"><mi>a<\/mi>/);
  assert.match(arr, /<mtd class="tex-center tex-bld tex-br" columnalign="center"><mi>b<\/mi>/);
  assert.match(arr, /<mtd class="tex-center tex-bl tex-bt tex-bbd" columnalign="center"><mi>c<\/mi>/);
  assert.match(body('\\begin{array}{*{3}{c}} a & b & c \\end{array}'), /(<mtd class="tex-center" columnalign="center">.*){3}/);
  assert.match(body('\\renewcommand{\\arraystretch}{1.5}\\renewcommand{\\arraycolsep}{9pt}\\begin{matrix} a \\end{matrix}'),
    /<mtable class="tex-matrix" style="--tex-stretch:1.5;--tex-colsep:0.9em">/);
  // A stretch that is not a number sets nothing.
  assert.doesNotMatch(body('\\renewcommand{\\arraystretch}{1;color:red}\\begin{matrix} a \\end{matrix}'), /style=/);
});

test('a commutative diagram is a table of objects and arrows', () => {
  const cd = body('\\begin{CD} A @>f>> B \\\\ @VgVV @AAhA \\\\ C @= D \\end{CD}', true);
  assert.match(cd, /^<mtable class="tex-cd" displaystyle="true">/);
  assert.equal((cd.match(/<mtr>/g) || []).length, 3);
  assert.match(cd, /<mo stretchy="true">→<\/mo>.*<mi>f<\/mi>/);
  assert.match(cd, /<mo stretchy="true" minsize="2.4em">↓<\/mo>/);
  assert.match(cd, /<mo stretchy="true" minsize="2.4em">↑<\/mo>/);
  assert.match(cd, /tex-cd-eq/);
  assert.equal(tex('\\begin{CD} A @>f> B \\end{CD}'), null);
  assert.equal(tex('\\begin{CD} A @>>> B'), null);
});

test('the braket and physics commands', () => {
  assert.equal(body('\\dv{f}{x}'), body('\\frac{\\mathrm{d} f}{\\mathrm{d} x}'));
  assert.equal(body('\\dv[2]{f}{x}'), body('\\frac{\\mathrm{d}^{2} f}{\\mathrm{d} x^{2}}'));
  assert.equal(body('\\pdv{f}{x}'), body('\\frac{\\partial f}{\\partial x}'));
  assert.equal(body('\\odv*{f}{x}'), body('\\frac{\\mathrm{d}}{\\mathrm{d} x}f'));
  assert.equal(body('\\qty(\\frac{a}{b})'), body('\\left( \\frac{a}{b}\\right)'));
  assert.equal(body('\\qty[x]'), body('\\left[ x\\right]'));
  assert.match(body('\\abs{x}'), /<mo fence="true" form="prefix" stretchy="true">\|<\/mo><mi>x<\/mi>/);
  assert.match(body('\\norm{v}'), /‖/);
  assert.match(body('\\bra{\\psi}'), /⟨/);
  assert.match(body('\\ket{\\psi}'), /⟩/);
  assert.match(body('\\braket{a|b}'), /⟨.*\|.*⟩/);
  assert.match(body('\\expval{A}{\\psi}'), /⟨.*<mi>ψ<\/mi>.*<mi>A<\/mi>.*<mi>ψ<\/mi>.*⟩/);
  assert.match(body('\\Set{x | x > 0}'), /\{.*<mo fence="true" form="infix" stretchy="true" lspace="0.05em" rspace="0.05em">\|<\/mo>.*\}/);
  assert.match(body('\\vb{F} = q\\vb{v}\\cross\\vb{B}'), /<mo class="tex-bold"[^>]*>×<\/mo>/);
  assert.match(body('\\grad f'), /<mi>𝛁<\/mi>/);
  assert.match(body('\\comm{A}{B}'), /\[.*,.*\]/);
});

test('mhchem: formulas, charges, states, arrows, isotopes and units', () => {
  const ce = app.ceToTex;
  assert.equal(ce('H2O'), '\\mathrm{H}_{2}\\mathrm{O}');
  assert.equal(ce('2H2 + O2 -> 2H2O'), '2\\mathrm{H}_{2} + \\mathrm{O}_{2} \\xrightarrow{} 2\\mathrm{H}_{2}\\mathrm{O}');
  assert.equal(ce('SO4^2-'), '\\mathrm{S}\\mathrm{O}_{4}^{2-}');
  assert.equal(ce('Ca^2+'), '\\mathrm{Ca}^{2+}');
  // Digits after a formula are a subscript, a sign after them its charge.
  assert.equal(ce('NO3-'), '\\mathrm{N}\\mathrm{O}_{3}^{-}');
  assert.equal(ce('NH4+'), '\\mathrm{N}\\mathrm{H}_{4}^{+}');
  assert.equal(ce('Ca2+'), '\\mathrm{Ca}_{2}^{+}');
  assert.equal(ce('OH-'), '\\mathrm{O}\\mathrm{H}^{-}');
  assert.equal(ce('BaSO4 v'), '\\mathrm{Ba}\\mathrm{S}\\mathrm{O}_{4} \\downarrow');
  assert.equal(ce('CO2 ^'), '\\mathrm{C}\\mathrm{O}_{2} \\uparrow');
  assert.equal(ce('NaCl(aq)'), '\\mathrm{Na}\\mathrm{Cl}(\\mathrm{aq})');
  assert.equal(ce('^{227}_{90}Th'), '{}^{227}_{90}\\mathrm{Th}');
  assert.equal(ce('CuSO4*5H2O'), '\\mathrm{Cu}\\mathrm{S}\\mathrm{O}_{4}\\,\\cdot\\,5\\mathrm{H}_{2}\\mathrm{O}');
  assert.equal(ce('N2 + 3H2 <=> 2NH3'), '\\mathrm{N}_{2} + 3\\mathrm{H}_{2} \\xrightleftharpoons{} 2\\mathrm{N}\\mathrm{H}_{3}');
  assert.equal(ce('A ->[\\Delta][heat] B'), '\\mathrm{A} \\xrightarrow[\\text{heat}]{\\Delta} \\mathrm{B}');
  assert.equal(ce('CH3-CH=CH2'), '\\mathrm{C}\\mathrm{H}_{3}\\mathord{-}\\mathrm{C}\\mathrm{H}\\mathord{=}\\mathrm{C}\\mathrm{H}_{2}');
  assert.equal(app.puToTex('75.3 J // mol K'), '75.3\\,\\frac{\\mathrm{J}}{\\mathrm{mol}\\,\\mathrm{K}}');
  assert.equal(app.puToTex('1.2e-3 m'), '1.2\\times 10^{-3}\\,\\mathrm{m}');
  assert.equal(app.puToTex('9.81 m/s^2'), '9.81\\,\\mathrm{m}/\\mathrm{s}^{2}');
  // In a formula, what \ce writes is drawn like any other TeX, and what
  // it cannot read is a formula that cannot be read.
  assert.match(body('\\ce{H2O}'), /<msub><mrow><mi mathvariant="normal">H<\/mi><\/mrow><mrow><mn>2<\/mn><\/mrow><\/msub>/);
  assert.equal(tex('\\ce{H2O ?? ¶}'), null);
  assert.equal(tex('\\ce{A ->[x B}'), null);
});

// With Temml's default options these are not drawn: the command's name in
// the error colour, and its arguments as maths, as Temml shows them.
test('the commands Temml leaves to a trusted page are shown by name', () => {
  for (const s of ['\\href{https://example.com}{x}', '\\url{https://example.com}', '\\includegraphics[width=1em]{a.png}',
    '\\class{c}{x}', '\\id{i}{x}', '\\style{color:red}{x}', '\\data{a=b}{x}', '\\htmlClass{c}{x}']) {
    const out = body(s);
    assert.match(out, /^<mtext class="tex-unknown">\\[a-zA-Z]+<\/mtext>/, s);
    assert.doesNotMatch(out, /href=|src=|<img|<a /, s);
  }
});

test('text: accents, small capitals, \\verb and \\char', () => {
  assert.equal(body("\\text{caf\\'e}"), '<mtext>café</mtext>');
  assert.equal(body('\\text{\\"{o}\\c{c}}'), '<mtext>öç</mtext>');
  assert.equal(body('\\textsc{Ab}'), '<mtext>Aʙ</mtext>');
  assert.equal(body('\\verb|a b|'), '<mtext class="tex-tt">a\u00a0b</mtext>');
  assert.equal(body('\\char"41'), '<mi>A</mi>');
  assert.equal(tex('\\char"110000'), null);
  assert.equal(tex('\\char0'), null);
});

test('\\mathchoice picks by where it is', () => {
  const mc = '\\mathchoice{D}{T}{S}{SS}';
  assert.match(body(mc, true), /<mi>D<\/mi>/);
  assert.match(body(mc), /<mi>T<\/mi>/);
  assert.match(body(`x^{${mc}}`), /<mi>S<\/mi>/);
  assert.match(body(`x^{y^{${mc}}}`), /<mi>SS<\/mi>|<mi>S<\/mi><mi>S<\/mi>/);
});

test('a font command on an operator draws the operator', () => {
  assert.equal(body('\\mathrm\\int_0^1 x'), '<msubsup><mo>∫</mo><mn>0</mn><mn>1</mn></msubsup><mi>x</mi>');
  assert.match(body('\\mathrm\\lim_{x\\to 0}'), /^<munder><mo form="prefix"[^>]*>lim<\/mo>/);
  assert.match(body('\\mathrm\\max_i'), /^<munder><mo[^>]*>max<\/mo><mi>i<\/mi><\/munder>$/);
  assert.match(body('\\boldsymbol\\int_a^b'), /^<msubsup><mo>∫<\/mo>/);
  assert.match(body('\\mathbf\\operatorname*{argmax}_x'), /^<munder>.*argmax.*<mi>x<\/mi><\/munder>$/);
});

test('a macro in text reads its arguments once', () => {
  assert.equal(body('\\def\\hello#1{Hi #1}\\text{\\hello{Bob}}'), '<mtext>Hi Bob</mtext>');
  assert.equal(body('\\newcommand{\\two}[2]{#1 and #2}\\text{\\two{a}{b}.}'), '<mtext>a and b.</mtext>');
});

test('a local definition ends with its group; a global one does not', () => {
  assert.equal(body('\\def\\a{x}{\\def\\a{y}\\a}\\a'), '<mrow><mi>y</mi></mrow><mi>x</mi>');
  assert.equal(body('{\\def\\a{z}{\\def\\a{y}\\a}\\a}'), '<mrow><mrow><mi>y</mi></mrow><mi>z</mi></mrow>');
  assert.match(body('{\\def\\a{y}}\\a'), /<mtext class="tex-unknown">\\a<\/mtext>$/);
  assert.match(body('\\def\\a{x}\\begin{matrix}\\def\\a{y}\\a\\end{matrix}\\a'), /<mi>y<\/mi>.*<\/mtable><mi>x<\/mi>$/);
  assert.equal(body('\\def\\a{x}{\\gdef\\a{y}}\\a'), '<mrow></mrow><mi>y</mi>');
  assert.equal(body('\\def\\a{x}{\\def\\a{z}\\global\\def\\a{y}}\\a'), '<mrow></mrow><mi>y</mi>');
  assert.equal(body('\\def\\a{x}\\gdef\\a{y}\\a'), '<mi>y</mi>');
});

test('a table is bounded in cells, and a column specification in length', () => {
  // One wide row and many short ones: a ruled table fills each short row
  // out to the widest, 3,240,000 cells from 7,233 characters.
  const ragged = `\\begin{matrix}\\hline ${'&'.repeat(1799)}${'\\\\x'.repeat(1799)}\\end{matrix}`;
  assert.equal(tex(ragged, true), null);
  const square = `\\begin{pmatrix}${Array(60).fill(Array(60).fill('x').join('&')).join('\\\\')}\\end{pmatrix}`;
  assert.ok(tex(square, true));
  // Nested repeats multiply: this is 12,500,000 characters of columns,
  // refused before any of it is made.
  eventually(() => {
    const t0 = performance.now();
    assert.equal(tex('\\begin{array}{*{50}{*{50}{*{50}{*{50}{cc}}}}}x\\end{array}'), null);
    const ms = performance.now() - t0;
    return ms < 150 || `took ${ms} ms`;
  });
  assert.match(body('\\begin{array}{*{2}{*{2}{c}}|} a & b & c & d \\end{array}'), /(<mtd class="tex-center[^"]*" columnalign="center">.*){4}/);
});

test('\\providecommand leaves a built-in command alone, and defines a new one', () => {
  assert.equal(body('\\providecommand{\\frac}{X}\\frac{a}{b}'), body('\\frac{a}{b}'));
  assert.equal(body('\\providecommand{\\alpha}{z}\\alpha'), body('\\alpha'));
  assert.equal(body('\\providecommand{\\Rset}{R}\\Rset'), body('R'));
});

test('an argument that draws nothing is still one child, and \\pmod is one', () => {
  assert.equal(body('\\frac\\hspace{0em}b'), '<mfrac><mrow></mrow><mi>b</mi></mfrac>');
  assert.match(body('x^\\pmod{n}'), /^<msup><mi>x<\/mi><mrow><mspace width="1em"><\/mspace>.*<\/mrow><\/msup>$/);
});

test('a % comment runs to the end of its line in a formula over several lines', () => {
  assert.equal(body('a % one\n+ b % two\n- c'), body('a + b - c'));
  assert.match(body('\\begin{align} a &= b % note\n\\\\ c &= d \\end{align}', true), /<mi>d<\/mi>/);
  assert.doesNotMatch(body('\\begin{align} a &= b % note\n\\\\ c &= d \\end{align}', true), /note/);
  // On one line, % is a percentage.
  assert.equal(body('50%'), '<mn>50</mn><mo>%</mo>');
  assert.equal(body('\\text{100\\%}\n+ x'), '<mtext>100%</mtext><mo>+</mo><mi>x</mi>');
});

test('a formula that ends early, or splits a group twice, is not drawn', () => {
  assert.equal(tex('\\sideset{_a}{^b}'), null);
  assert.equal(tex('{a \\over b \\over c}'), null);
  // Nesting through \over and the switches is bounded like any other.
  assert.equal(tex(`${'{a\\over '.repeat(2000)}b${'}'.repeat(2000)}`), null);
  assert.equal(tex(`${'{\\bf '.repeat(3000)}x${'}'.repeat(3000)}`), null);
});

test('\\\\* breaks a row, and [t], [b], [c] place a table without being drawn', () => {
  assert.doesNotMatch(body('\\begin{aligned} a \\\\* b \\end{aligned}', true), /\*|∗/);
  assert.doesNotMatch(body('a \\\\* b', true), /\*|∗/);
  assert.doesNotMatch(body('\\begin{aligned}[t] a \\\\ b \\end{aligned}'), /\[|t<\/mi>/);
  assert.doesNotMatch(body('\\begin{array}[b]{c} x \\end{array}'), /\[|b<\/mi>/);
});

test('a sign where TeX makes it unary has no operator space', () => {
  for (const [src, sign] of [['x = -1', '−'], ['f(-x)', '−'], ['(1, -2)', '−'], ['x = \\pm 2', '±'], ['-a', '−']]) {
    assert.ok(body(src).includes(`<mo form="prefix" lspace="0em" rspace="0em">${sign}</mo>`), src);
  }
  assert.equal(body('a - b'), '<mi>a</mi><mo>−</mo><mi>b</mi>');
});

test('the bold alphabets: \\mathbf and \\boldsymbol', () => {
  assert.equal(body('\\mathbf{\\nabla}'), '<mrow><mi>𝛁</mi></mrow>');
  assert.equal(body('\\boldsymbol\\partial'), '<mi>𝝏</mi>');
  // \boldsymbol makes the italic bold italic and the upright bold.
  assert.equal(body('\\boldsymbol{x}\\boldsymbol{\\alpha}'), '<mrow><mi>𝒙</mi></mrow><mrow><mi>𝜶</mi></mrow>');
  assert.equal(body('\\boldsymbol{0}\\boldsymbol{\\Sigma}'), '<mrow><mn>𝟎</mn></mrow><mrow><mi>𝚺</mi></mrow>');
});

test('symbols typed as themselves are drawn as their commands are', () => {
  assert.equal(body('∞'), body('\\infty'));
  assert.equal(body('∂f'), body('\\partial f'));
  assert.equal(body('⋯'), body('\\cdots'));
  assert.equal(body('Δx'), body('\\Delta x'));
  assert.equal(body('∇'), body('\\nabla'));
  assert.equal(body('\\mathbf{Δ}'), body('\\mathbf{\\Delta}'));
});

test('\\dots is centred before an operator, low before anything else', () => {
  assert.match(body('x_1 + \\dots + x_n'), /<mo>\+<\/mo><mi>⋯<\/mi><mo>\+<\/mo>/);
  assert.match(body('a_1 = \\dots = a_n'), /<mi>⋯<\/mi>/);
  assert.match(body('\\dots \\leq b'), /<mi>⋯<\/mi>/);
  assert.match(body('a_1, \\dots, a_n'), /<mi>…<\/mi>/);
  assert.match(body('(a, \\dots)'), /<mi>…<\/mi>/);
});

test(':= is one relation, and \\middle has thin spaces', () => {
  assert.equal(body('x := y'), '<mi>x</mi><mrow><mo lspace="0.2222em" rspace="0em">:</mo><mo lspace="0em">=</mo></mrow><mi>y</mi>');
  // One child, so a script on it leaves two.
  assert.match(body('a :=^2 b'), /^<mi>a<\/mi><msup><mrow><mo[^>]*>:<\/mo><mo[^>]*>=<\/mo><\/mrow><mn>2<\/mn><\/msup>/);
  assert.match(body('\\left(A\\middle| B\\right)'), /<mo fence="true" form="infix" stretchy="true" lspace="0.05em" rspace="0.05em">\|<\/mo>/);
});

test('text: dashes, nested styles and \\underbar', () => {
  assert.equal(body('\\text{1990--2000---ok}'), '<mtext>1990–2000—ok</mtext>');
  assert.equal(body('\\texttt{a--b}'), '<mtext class="tex-tt">a--b</mtext>');
  assert.equal(body('\\text{\\emph{a \\emph{b}}}'), '<mrow><mtext class="tex-it">a\u00a0</mtext><mtext>b</mtext></mrow>');
  assert.equal(body('\\textsf{\\textbf{H}}'), '<mtext class="tex-sf tex-bf">H</mtext>');
  assert.equal(body('\\underbar{X}'), '<mrow class="tex-underline"><mtext>X</mtext></mrow>');
});

test('\\pdv with variables in a list is the mixed partial', () => {
  assert.equal(body('\\pdv{f}{x,y}'), body('\\frac{\\partial^{2} f}{\\partial x\\,\\partial y}'));
  assert.equal(body('\\pdv*{f}{x,y}'), body('\\frac{\\partial^{2}}{\\partial x\\,\\partial y}f'));
});

test('a reference inside a tag is followed, one that comes back is ??, and copies are charged', () => {
  // Each tag refers twice, in maths, to the one before: the work doubles
  // at every step, and the chain stops at a formula's bound.
  const doc = app.newTexDocument();
  assert.ok(tex('x\\tag{1}\\label{l0}', true, doc));
  let failed = 0;
  const t0 = performance.now();
  for (let k = 1; k <= 16; k++) if (tex(`x\\tag{$\\ref{l${k - 1}}\\ref{l${k - 1}}$}\\label{l${k}}`, true, doc) === null) failed++;
  assert.ok(performance.now() - t0 < 5000, `took ${performance.now() - t0} ms`);
  assert.ok(failed > 0, 'the chain stops at a bound');
  // One step is followed: the tag of l1 shows the tag of l0.
  const one = app.newTexDocument();
  tex('x\\tag{7}\\label{a}', true, one);
  assert.match(body('\\ref{a}', false, one), /<mtext>7<\/mtext>/);
  // And a reference in a tag: \tag{$\ref{a}'$} is (1′).
  const primed = app.newTexDocument();
  tex('\\begin{equation}x\\label{a}\\end{equation}', true, primed);
  tex("y\\tag{$\\ref{a}'$}\\label{b}", true, primed);
  assert.match(body('\\eqref{b}', false, primed), /<msup><mtext>1<\/mtext><mrow><mo>′<\/mo><\/mrow><\/msup>/);
  // A tag that refers to itself is ??.
  assert.match(tex('x\\tag{$\\ref{s}$}\\label{s}', true), /<mtext>\?\?<\/mtext>/);
  // A reference costs a parser of its own, and is charged as one.
  const many = app.newTexDocument();
  tex('x\\tag{1}\\label{a}', true, many);
  const spent = many.work;
  assert.ok(tex(Array(100).fill('\\ref{a}').join('+'), false, many));
  assert.ok(many.work - spent >= 100 * 1000, `work ${many.work - spent}`);
});

test('one formula cannot spend the reply\'s budget, and a reply\'s MathML is bounded', () => {
  const doc = app.newTexDocument();
  const heavy = `\\def\\b{z}${'\\b'.repeat(2600)}`;
  for (let k = 0; k < 10; k++) assert.equal(tex(heavy, false, doc), null);
  assert.ok(tex('\\def\\c{y}\\c', false, doc), 'a formula with a macro, after ten that failed, is still drawn');
  const big = `\\begin{pmatrix}${Array(60).fill(Array(60).fill('a').join('&')).join('\\\\')}\\end{pmatrix}`;
  const out = app.newTexDocument();
  let drawn = 0;
  while (tex(big, true, out) !== null && drawn < 1000) drawn++;
  assert.ok(drawn > 5 && drawn < 1000, `drew ${drawn}`);
  assert.equal(tex('x', false, out), null, 'nothing more once the reply has drawn its share');
});

test('a formula that only defines is drawn as nothing, and its macro reaches the next', () => {
  const doc = app.newTexDocument();
  assert.equal(tex('\\gdef\\Rset{\\mathbb{R}}', false, doc), '<math class="tex"></math>');
  assert.equal(body('\\Rset', false, doc), body('\\mathbb{R}'));
});

test('mhchem: charges before a state or a comma, labels as text, and white space', () => {
  assert.equal(app.ceToTex('H+(aq) + OH-(aq) -> H2O(l)'),
    '\\mathrm{H}^{+}(\\mathrm{aq}) + \\mathrm{O}\\mathrm{H}^{-}(\\mathrm{aq}) \\xrightarrow{} \\mathrm{H}_{2}\\mathrm{O}(\\mathrm{l})');
  assert.equal(app.ceToTex('Na+, Cl-'), '\\mathrm{Na}^{+}, \\mathrm{Cl}^{-}');
  // A bond stays a bond.
  assert.match(app.ceToTex('CH3-(CH2)4-CH3'), /_\{3\}\\mathord\{-\}\(/);
  // A braced label is text, as mhchem writes it; a word of small letters
  // is a word, and the rest are formulas.
  assert.equal(app.ceToTex('A ->[{text above}][{text below}] B'), '\\mathrm{A} \\xrightarrow[\\text{text below}]{\\text{text above}} \\mathrm{B}');
  assert.equal(app.ceToTex('A ->[conc. H2SO4] B'), '\\mathrm{A} \\xrightarrow{\\text{conc.}\\ \\mathrm{H}_{2}\\mathrm{S}\\mathrm{O}_{4}} \\mathrm{B}');
  assert.equal(app.ceToTex('A ->[UV light] B'), '\\mathrm{A} \\xrightarrow{\\mathrm{U}\\mathrm{V}\\ \\text{light}} \\mathrm{B}');
  assert.equal(app.ceToTex('H2O\r\n+\u00a0O2'), app.ceToTex('H2O + O2'));
  assert.equal(app.puToTex('1.5 \\times 10^{-3} M'), '1.5 \\times 10^{-3}\\,\\mathrm{M}');
  assert.equal(app.puToTex('1.2e3 \\pm 0.1e3 m'), '1.2\\times 10^{3} \\pm 0.1\\times 10^{3}\\,\\mathrm{m}');
});

test('a script on nothing, and a \\sideset on a drawn operator, keep their children', () => {
  assert.equal(body('\\hspace{0em}^2'), '<msup><mrow></mrow><mn>2</mn></msup>');
  assert.equal(body('\\kern0pt_1'), '<msub><mrow></mrow><mn>1</mn></msub>');
  assert.match(body('\\sideset{_a}{^b}\\hspace{0em}'), /^<mmultiscripts><mrow><\/mrow><mrow><\/mrow><mi>b<\/mi><mprescripts>/);
  assert.match(body('\\sideset{_a}{^b}\\mathbf\\sum'), /^<mmultiscripts><mo movablelimits="false">∑<\/mo>/);
  assert.match(body('\\sideset{_a}{^b}\\mathrm\\int'), /^<mmultiscripts><mo movablelimits="false">∫<\/mo>/);
  assert.match(body('\\sideset{_a}{^b}\\sideset{_c}{^d}\\sum'), /^<mmultiscripts><mmultiscripts><mo movablelimits="false">∑<\/mo>/);
});

test('a font command keeps an operator or a brace what it is', () => {
  assert.equal(body('\\mathbf\\sum\\limits_i'), '<munder><mo movablelimits="false">∑</mo><mi>i</mi></munder>');
  assert.match(body('\\mathbf\\underbrace{x}_n'), /^<munder><munder>.*⏟<\/mo><\/munder><mi>n<\/mi><\/munder>$/);
});

test('a sign after a closed bracket, a factorial or a percentage is binary', () => {
  for (const src of ['\\left(x\\right) - 1', '\\abs{x} - 1', '\\qty(x) - 1', 'n! - 1', '50% + 50%']) {
    assert.doesNotMatch(body(src), /form="prefix" lspace="0em"/, src);
  }
  // A function before \left keeps its bracket: no thin space.
  assert.doesNotMatch(body('\\sin\\left(x\\right)'), /mspace/);
});

test('a character typed that is an operator stays one', () => {
  assert.equal(body('A ⊕ B'), '<mi>A</mi><mo>⊕</mo><mi>B</mi>');
  assert.equal(body('A ⊥ B'), '<mi>A</mi><mo>⊥</mo><mi>B</mi>');
  assert.equal(body('x ↑ y'), '<mi>x</mi><mo>↑</mo><mi>y</mi>');
});

test('% comments: a control word stays whole, \\verb keeps its %, and one line of display keeps it', () => {
  assert.equal(body('a = \\alpha% comment\nb'), body('a = \\alpha b'));
  assert.match(body('\\begin{aligned}\na &= \\verb|50%| \\\\\nb &= 2\n\\end{aligned}'), /<mtext class="tex-tt">50%<\/mtext>/);
  assert.equal(app.renderMarkdown('$$\n50%\n$$'), '<div class="math-display"><math class="tex" display="block"><mn>50</mn><mo>%</mo></math></div>');
});

test('\\begingroup and \\endgroup end a local definition', () => {
  assert.equal(body('\\begingroup\\def\\x{1}\\x\\endgroup\\x'), '<mrow><mn>1</mn></mrow><mtext class="tex-unknown">\\x</mtext>');
});

test('\\dots before \\notag is low, and before an extensible arrow centred', () => {
  assert.match(body('a_1, \\dots \\notag'), /<mi>…<\/mi>$/);
  assert.match(body('A \\xrightarrow{f} \\dots \\xrightarrow{f} B'), /<mi>⋯<\/mi>/);
});

test('\\pdv{x,y} is the mixed partial operator', () => {
  assert.equal(body('\\pdv{x,y}'), body('\\frac{\\partial^{2}}{\\partial x\\,\\partial y}'));
});

test('mhchem: labels read whole when they hold braces, maths or a command; \\pu numbers', () => {
  for (const src of ['A ->[\\pu{200 °C}] B', 'A ->[\\text{room temp}] B', 'A ->[$T > 0$, heat] B', 'A ->[{text \\textbf{bold}}] B']) {
    assert.ok(tex(`\\ce{${src}}`), src);
  }
  assert.equal(app.puToTex('10^{-3} M'), '10^{-3}\\,\\mathrm{M}');
  assert.equal(app.puToTex('10^-3 M'), '10^{-3}\\,\\mathrm{M}');
  assert.equal(app.puToTex('1.2e{-3} m'), '1.2\\times 10^{-3}\\,\\mathrm{m}');
});

test('the cells of one formula are bounded together, and what \\ce writes is charged', () => {
  // Eighty tables of 10,000 cells each from 415 characters.
  const t = `\\def\\t{\\begin{array}{*{50}{|c|c}|}\\hline ${'\\\\'.repeat(99)} \\end{array}}`;
  eventually(() => {
    const t0 = performance.now();
    assert.equal(tex(t + '\\t'.repeat(80), true), null);
    const ms = performance.now() - t0;
    return ms < 1000 || `took ${ms} ms`;
  });
  // Two tables of 6,000 cells are past the bound that one is within.
  const six = `\\def\\t{\\begin{array}{*{50}{|c|c}|}\\hline ${'\\\\'.repeat(59)} \\end{array}}`;
  assert.ok(tex(`${six}\\t`, true));
  assert.equal(tex(`${six}\\t\\t`, true), null);
  // \ce is linear in its length: one of 2,000 atoms takes about as long
  // as four of 500. Each is timed at its best of five, the two in turn, so
  // a load on the machine falls on both.
  eventually(() => {
    let long = Infinity;
    let short = Infinity;
    for (let k = 0; k < 5; k++) {
      let t0 = performance.now();
      app.ceToTex('H'.repeat(2000));
      long = Math.min(long, performance.now() - t0);
      t0 = performance.now();
      for (let j = 0; j < 4; j++) app.ceToTex('H'.repeat(500));
      short = Math.min(short, performance.now() - t0);
    }
    return long < 2.5 * short + 1 || `${long} ms against ${short} ms`;
  });
  // What it writes is read again, and charged as a macro's text is.
  const doc = app.newTexDocument();
  assert.ok(tex('\\ce{H2O}', false, doc));
  assert.ok(doc.work >= app.ceToTex('H2O').length, `work ${doc.work}`);
});

test('\\providecommand asks about a name without copying the reply', () => {
  // A reply of 100,000 macros, then 1,000 \providecommand of a built-in
  // name: copying the reply for each would take seconds.
  const doc = app.newTexDocument();
  assert.ok(tex('\\gdef\\Q{}', false, doc));
  const def = doc.macros.get('Q');
  for (let i = 0; i < 100000; i++) doc.macros.set(`Q${i}`, def);
  eventually(() => {
    const t0 = performance.now();
    for (let k = 0; k < 10; k++) {
      assert.ok(tex('\\def\\p{\\providecommand\\alpha{}}\\def\\q{\\p\\p\\p\\p\\p\\p\\p\\p\\p\\p}\\q\\q\\q\\q\\q\\q\\q\\q\\q\\q x', false, doc));
    }
    const ms = performance.now() - t0;
    return ms < 1000 || `took ${ms} ms`;
  });
});

test('copying a reply\'s definitions for every formula is charged, and a spent reply draws nothing more', () => {
  const doc = app.newTexDocument();
  assert.ok(tex('\\gdef\\a{1}\\gdef\\b{2}', false, doc));
  const spent = doc.work;
  const copy = app.texSnapshot(doc);
  assert.equal(copy.macros.size, 2);
  assert.ok(doc.work > spent, 'the copy is charged');
  // Spaces copy and draw nothing: these spend the reply's share in a few
  // formulas. The formulas after them are shown as written.
  const light = `\\def\\a{}${'\\a'.repeat(900)}${' '.repeat(6000)}y`;
  const html = app.renderMarkdown(`${Array(20).fill(`\\(${light}\\)`).join('\n\n')}\n\n\\(x\\)`);
  assert.match(html, /<p>\\\(x\\\)<\/p>$/);
  // A reply charges the copy it keeps for each formula: 1,200 definitions,
  // fifteen formulas that spend most of its share, then 200 formulas that
  // only the copies stop.
  const name = (i) => (i < 26 ? '' : name(Math.floor(i / 26) - 1)) + String.fromCharCode(97 + (i % 26));
  const defs = [0, 1, 2].map((f) => `\\(${Array.from({ length: 400 }, (_, k) => `\\gdef\\Q${name(f * 400 + k)}{}`).join('')}\\)`);
  const most = app.renderMarkdown([...defs, ...Array(15).fill(`\\(${light}\\)`), '\\(x\\) '.repeat(200)].join('\n\n'));
  assert.equal((most.match(/<mi>y<\/mi>/g) || []).length, 15);
  const drawn = (most.match(/<mi>x<\/mi>/g) || []).length;
  assert.ok(drawn > 0 && drawn < 200, `drew ${drawn} of 200`);
});

test('a row that starts with [ on the line after \\\\ keeps its bracket', () => {
  const ml = body('\\begin{aligned}[L_x, L_y] &= i\\hbar L_z \\\\\n[L_y, L_z] &= i\\hbar L_x\\end{aligned}');
  assert.equal((ml.match(/<mo stretchy="false">\[<\/mo>/g) || []).length, 2);
  // Right after it, the bracket is spacing.
  assert.doesNotMatch(body('\\begin{aligned}a &= b \\\\[2pt] c &= d\\end{aligned}'), /\[|2pt/);
});

test('\\pdv does not split at a comma inside brackets or a set', () => {
  assert.equal(body('\\pdv{(u,v)}{(x,y)}'), body('\\frac{\\partial (u,v)}{\\partial (x,y)}'));
  assert.equal(body('\\pdv{f}{\\{x,y\\}}'), body('\\frac{\\partial f}{\\partial \\{x,y\\}}'));
});

test('a sign after an operator with limits, or after a space, is unary; first in a right-hand column, binary', () => {
  const unary = /<mo form="prefix" lspace="0em" rspace="0em">−<\/mo>/;
  assert.match(body('\\sum_i -a_i'), unary);
  assert.match(body('\\int_0^1 -f'), unary);
  assert.match(body('x = \\; -1'), unary);
  assert.match(body('x = \\quad -1'), unary);
  // amsmath starts a right-hand column with {}: &+ c is binary.
  assert.match(body('\\begin{aligned}a &= b \\\\ &+ c\\end{aligned}'), /<mtd class="tex-left"[^>]*><mo form="infix">\+<\/mo>/);
  // The left-hand column, and the columns of cases, start with nothing.
  assert.match(body('\\begin{aligned}-a &= b\\end{aligned}'), /<mtd class="tex-right"[^>]*><mo form="prefix" lspace="0em" rspace="0em">−<\/mo>/);
  assert.match(body('\\begin{cases}-1 & x<0\\end{cases}'), unary);
});

test('a dense formula of macros is drawn: a sum of 200 \\ket, a 14 by 14 matrix of \\mel', () => {
  const kets = Array.from({ length: 200 }, (_, i) => `\\ket{\\psi_{${i}}}`).join(' + ');
  assert.ok(tex(kets), 'sum of 200 \\ket');
  const mel = `\\begin{pmatrix}${Array.from({ length: 14 }, (_, i) => Array.from({ length: 14 }, (_, j) => `\\mel{${i}}{H}{${j}}`).join('&')).join('\\\\')}\\end{pmatrix}`;
  assert.ok(tex(mel, true), '14 by 14 \\mel');
});

test('references drawn again count as expansions, and what they draw in one formula is bounded', () => {
  // Each tag refers twice to the one before, over a leaf of 4000
  // characters: two levels draw four leaves, three draw eight.
  const doc = app.newTexDocument();
  assert.ok(tex(`x\\tag{$${'a+'.repeat(1999)}a$}\\label{c0}`, true, doc));
  for (let k = 1; k <= 2; k++) assert.ok(tex(`x\\tag{$\\ref{c${k - 1}}\\ref{c${k - 1}}$}\\label{c${k}}`, true, doc), `level ${k}`);
  assert.equal(tex('x\\tag{$\\ref{c2}\\ref{c2}$}\\label{c3}', true, doc), null);
  // A reference is an expansion: a formula holds a thousand.
  const many = app.newTexDocument();
  tex('x\\tag{1}\\label{a}', true, many);
  assert.ok(tex(Array(1000).fill('\\ref{a}').join(''), false, many));
  assert.equal(tex(Array(1001).fill('\\ref{a}').join(''), false, many), null);
  // The tags of a reply that refer to each other twice over, twelve
  // deep, draw a bounded reply.
  const tags = [];
  for (let i = 0; i < 12; i++) tags.push(`\\[\\begin{equation}x\\tag{$\\ref{a${i + 1}}\\ref{a${i + 1}}$}\\label{a${i}}\\end{equation}\\]`);
  tags.push(`\\[\\begin{equation}x\\tag{$${'a+'.repeat(500)}a$}\\label{a12}\\end{equation}\\]`);
  const html = app.renderMarkdown(tags.join('\n\n'));
  assert.ok(html.length < 2000000, `${html.length} bytes`);
});

test('a negative or empty space passes over too, and a \\rule is an atom', () => {
  const unary = /<mo form="prefix" lspace="0em" rspace="0em">−<\/mo>/;
  assert.match(body('x = \\! -1'), unary);
  assert.match(body('x = \\hspace{0em} -1'), unary);
  assert.match(body('x = \\kern-1pt -1'), unary);
  assert.doesNotMatch(body('\\rule{1em}{1em} - 1'), /form="prefix"/);
  assert.doesNotMatch(body('x = {} -1'), /form="prefix"/);
});

test('\\\\ takes a length on its own line as spacing, and * only right after it', () => {
  const rows = (ml) => ml.split('<mtr>').length - 1;
  for (const src of ['a &= b \\\\ [6pt] c &= d', 'a \\\\[-3pt] c', 'a \\\\[\\jot] c', 'a \\\\[2\\jot] c', 'a \\\\*[2pt] c', 'a \\\\[.5em] c',
    'a \\\\[0.5\\baselineskip] c', 'a \\\\[\\medskipamount] c', 'a \\\\[2pt plus 1pt] c', 'a \\\\[2pt plus 1fil minus 2pt] c', 'a \\\\[+6pt] c', 'a \\\\[-\\jot] c']) {
    const ml = body(`\\begin{aligned}${src}\\end{aligned}`);
    assert.equal(rows(ml), 2, src);
    assert.doesNotMatch(ml, /\[|pt|em|jot|∗/, src);
  }
  // A bracket that holds no length, or that is on the next line, starts
  // the row; so does a * on the next line.
  assert.match(body('\\begin{aligned}a \\\\[x, y] c\\end{aligned}'), /<mo stretchy="false">\[<\/mo><mi>x<\/mi>/);
  // A command that is not a length register is not a length.
  assert.match(body('\\begin{aligned}a \\\\ [\\eta] c\\end{aligned}'), /<mo stretchy="false">\[<\/mo><mi>η<\/mi>/);
  assert.match(body('\\begin{aligned}a \\\\[\\eta] c\\end{aligned}'), /<mo stretchy="false">\[<\/mo><mi>η<\/mi>/);
  assert.match(body('\\begin{aligned}a \\\\[3] c\\end{aligned}'), /<mo stretchy="false">\[<\/mo><mn>3<\/mn>/);
  // A unit with no number, or a sign before a command, is not a length.
  assert.match(body('\\begin{aligned}a \\\\ [cm] c\\end{aligned}'), /<mo stretchy="false">\[<\/mo><mi>c<\/mi><mi>m<\/mi>/);
  assert.match(body('\\begin{aligned}a \\\\ [-\\lambda] c\\end{aligned}'), /<mo stretchy="false">\[<\/mo><mo[^>]*>−<\/mo><mi>λ<\/mi>/);
  assert.match(body('\\begin{aligned}a \\\\\n[6pt] c\\end{aligned}'), /<mo stretchy="false">\[<\/mo><mn>6<\/mn>/);
  assert.match(body('\\begin{aligned}a \\\\\n* c\\end{aligned}'), /<mtd[^>]*><mo>∗<\/mo><mi>c<\/mi>/);
});

test('an operator drawn as a word keeps a wide space and an italic letter', () => {
  assert.match(body('\\operatorname*{arg\\quad max}_x', true), /<mspace width="1em"><\/mspace>/);
  assert.match(body('\\mathop{\\alpha}_x', true), /<mi>α<\/mi>/);
  assert.match(body('\\operatorname*{arg\\,max}_x', true), /<mo[^>]*>arg max<\/mo>/);
});

test('the parsers of one formula read 100,000 characters between them', () => {
  // Each \text{$...$} reads with a parser of its own, and each parser
  // may grow to 20,000 characters: fifty of them drew 8 MB.
  const grow = `\\def\\D#1{${'#1'.repeat(64)}}\\edef\\M{\\D{\\D{xxxx}}}`;
  assert.equal(tex(grow + '\\text{$\\M$}'.repeat(50)), null);
  assert.ok(tex(grow + '\\text{$\\M$}'.repeat(4)));
  // \ce writes several times what it reads, for a parser of its own.
  const ce = `\\def\\c{\\ce{${'H2O '.repeat(450)}}}`;
  assert.equal(tex(ce + '\\c'.repeat(10)), null);
  assert.ok(tex(ce + '\\c'));
  assert.ok(tex('\\text{$x$}'.repeat(200)));
  // What a parser of its own adds by expanding counts too.
  assert.equal(tex(grow + '\\sqrt[\\M]{1}'.repeat(8)), null);
  assert.ok(tex(grow + '\\sqrt[\\M]{1}'.repeat(4)));
});

test('a run of digits after \\\\[ is read once', () => {
  // The same rows with the bracket on the next line, where it is not
  // read as spacing, are the measure.
  const digits = (sep) => Array(12).fill(`$$a\\\\${sep}[${'1'.repeat(7990)}$$`).join('\n\n');
  const spaces = (sep) => Array(12).fill(`$$a\\\\${sep}[${' '.repeat(7990)}x$$`).join('\n\n');
  const best = (src) => {
    let t = Infinity;
    for (let k = 0; k < 3; k++) {
      const t0 = performance.now();
      app.renderMarkdown(src);
      t = Math.min(t, performance.now() - t0);
    }
    return t;
  };
  for (const make of [digits, spaces]) {
    eventually(() => {
      const same = best(make(''));
      const next = best(make('\n'));
      return same < 5 * next + 50 || `same line ${same} ms, next line ${next} ms`;
    });
  }
});

test('the parsers of one reply read 500,000 characters between them, failed formulas and the second pass included', () => {
  const heavy = `\\gdef\\a{${'x^2_3+'.repeat(1300)}}`;
  const doc = app.newTexDocument();
  tex(heavy, false, doc);
  for (let k = 0; k < 100; k++) tex('\\a{', false, doc);
  assert.equal(tex('x', false, doc), null);
  // What the formulas say themselves counts, without a macro.
  const plain = app.newTexDocument();
  const defs = `${'\\def\\q{}'.repeat(970)}x`;
  for (let k = 0; k < 64; k++) assert.ok(tex(defs, false, plain) !== null, `formula ${k}`);
  assert.equal(tex(defs, false, plain), null);
  // The second pass reads on from where the first stopped.
  const before = app.texSnapshot(doc);
  assert.equal(app.texAgain(before, doc).read, doc.read);
  // A macro that reads much and draws nothing, so the MathML bound is not
  // what stops the second pass.
  const quiet = `\\gdef\\a{${'\\def\\q{}'.repeat(970)}}`;
  const refs = Array.from({ length: 40 }, () => '\\(\\ref{z}\\a\\)');
  const html = app.renderMarkdown([`\\(${quiet}\\)`, ...refs, '\\[\\begin{equation}x\\label{z}\\end{equation}\\]'].join('\n\n'));
  const resolved = (html.match(/<mtext>1<\/mtext>/g) || []).length;
  assert.ok(resolved > 0 && resolved < 40, `${resolved} drawn again`);
});

test('\\pu is linear in its length, in a run of spaces or of digits', () => {
  // One of 2,000 characters takes about as long as four of 500, each timed
  // at its best of five, the two in turn.
  const forms = [(n) => `a${' '.repeat(n - 2)}b`, (n) => '1'.repeat(n), (n) => `${'1'.repeat(n - 2)}e5`];
  for (const form of forms) {
    eventually(() => {
      let long = Infinity;
      let short = Infinity;
      for (let k = 0; k < 5; k++) {
        let t0 = performance.now();
        for (let j = 0; j < 10; j++) app.puToTex(form(2000));
        long = Math.min(long, performance.now() - t0);
        t0 = performance.now();
        for (let j = 0; j < 40; j++) app.puToTex(form(500));
        short = Math.min(short, performance.now() - t0);
      }
      return long < 2.5 * short + 1 || `${form(4)}: ${long} ms against ${short} ms`;
    });
  }
  assert.equal(app.puToTex(' 1.5e-3  kg m s^-2 '), '1.5\\times 10^{-3}\\,\\mathrm{kg}\\,\\mathrm{m}\\,\\mathrm{s}^{-2}');
});

test('a command name of up to 100 letters is read', () => {
  assert.ok(tex(`\\def\\${'a'.repeat(100)}{x}\\${'a'.repeat(100)}`));
  assert.equal(tex(`\\def\\${'a'.repeat(101)}{x}\\${'a'.repeat(101)}`), null);
  assert.equal(tex(`\\text{\\${'a'.repeat(101)}}`), null);
  // A parameter glued after a name of 100 letters keeps its space.
  assert.equal(tex(`\\def\\f#1{\\${'a'.repeat(100)}#1}\\def\\${'a'.repeat(100)}{y}\\f{b}`), tex('yb'));
});

test('gluing to a long run of letters, and \\providecommand on a built-in, cost the same as their plain kin', () => {
  const best = (src) => {
    let t = Infinity;
    for (let k = 0; k < 3; k++) {
      const t0 = performance.now();
      app.renderMarkdown(src);
      t = Math.min(t, performance.now() - t0);
    }
    return t;
  };
  const pairs = [
    // A macro's argument glued after the letters before it, or after a digit.
    [`\\(\\gdef\\f#1{${'#1'.repeat(3900)}}\\) ${'\\(\\f{aaaaa}\\) '.repeat(5)}`, `\\(\\gdef\\f#1{${'#1'.repeat(3900)}}\\) ${'\\(\\f{1aaaa}\\) '.repeat(5)}`],
    // A comment after a run of letters, or after a space.
    [Array(12).fill(`\\(${'a'.repeat(4000)}${'%\n'.repeat(1990)}\\)`).join(' '), Array(12).fill(`\\(${'a'.repeat(4000)} ${'%\n'.repeat(1990)}\\)`).join(' ')],
    // \providecommand on a built-in name, or on one it defined before.
    [`\\(\\gdef\\p{${'\\providecommand\\frac{}'.repeat(200)}}\\) ${'\\(\\p\\p\\p\\p{\\) '.repeat(200)}`, `\\(\\gdef\\p{${'\\providecommand\\zzzz{}'.repeat(200)}}\\) ${'\\(\\p\\p\\p\\p{\\) '.repeat(200)}`],
  ];
  for (const [slow, plain] of pairs) {
    eventually(() => {
      const a = best(slow);
      const b = best(plain);
      return a < 3 * b + 30 || `${a} ms against ${b} ms`;
    });
  }
});

test('a formula that takes the reply past its MathML bound is not drawn, and spends it', () => {
  const m20 = `\\begin{matrix}${Array(20).fill(Array(20).fill('a').join('&')).join('\\\\')}\\end{matrix}`;
  const near = app.newTexDocument();
  near.output = 1990000;
  assert.ok(tex('x', false, near));
  assert.equal(tex(m20, true, near), null);
  assert.equal(tex('x', false, near), null);
});

test('a table\'s cells are charged to the reply, a diagram\'s counted as a table\'s', () => {
  const m20 = `\\begin{matrix}${Array(20).fill(Array(20).fill('a').join('&')).join('\\\\')}\\end{matrix}`;
  const doc = app.newTexDocument();
  assert.ok(tex(m20, true, doc));
  assert.ok(doc.work >= 400 * 200, `work ${doc.work}`);
  // A formula that fails after its table is charged as well.
  const spent = doc.work;
  assert.equal(tex(`${m20}{`, true, doc), null);
  assert.ok(doc.work - spent >= 400 * 200, `work ${doc.work - spent}`);
  // A diagram's arrows are its cells.
  const cd = app.newTexDocument();
  assert.ok(tex(`\\def\\a{${'@='.repeat(490)}}\\edef\\b{\\begin{CD}${'\\a'.repeat(10)}\\end{CD}}\\b`, true, cd));
  assert.ok(cd.work >= 4900 * 200, `work ${cd.work}`);
});

test('drawing a formula again with the reply\'s labels is charged, and stops once the reply is spent', () => {
  const doc = app.newTexDocument();
  assert.ok(tex(`\\begin{gather}${Array.from({ length: 300 }, (_, i) => `x\\label{k${i}}`).join('\\\\')}\\end{gather}`, true, doc));
  const before = app.texSnapshot(doc);
  const spent = doc.work;
  assert.equal(app.texAgain(before, doc).labels.size, 300);
  assert.ok(doc.work - spent >= 600 * 64, `work ${doc.work - spent}`);
  doc.work = 100000000 - 1000;
  assert.equal(app.texAgain(before, doc), null);
});

test('a reply spent before its second pass leaves a reference to a later label as first drawn', () => {
  const heavy = `\\(\\def\\b{z}${'\\b'.repeat(2600)}\\)`;
  const html = app.renderMarkdown(['\\(\\ref{z}\\)', ...Array(25).fill(heavy), '\\[\\begin{equation}x\\label{z}\\end{equation}\\]'].join('\n\n'));
  assert.match(html, /<mtext>\?\?<\/mtext>/);
});

test('mhchem: words of small letters are text, and what lies between them one formula', () => {
  const label = (src) => app.ceToTex(`A ->[${src}] B`).replace(/^\\mathrm\{A\} \\xrightarrow\{(.*)\} \\mathrm\{B\}$/, '$1');
  assert.equal(label('\\Delta H'), '\\Delta \\mathrm{H}');
  assert.equal(label('\\Delta G < 0'), '\\Delta \\mathrm{G} < 0');
  assert.equal(label('\\frac 1 2'), '\\frac 1 2');
  assert.equal(label('\\Delta heat'), '\\Delta\\ \\text{heat}');
  assert.equal(label('cat. \\Delta'), '\\text{cat.}\\ \\Delta');
  for (const src of ['\\ce {H2O}', '2 \\ce{H2O}', '\\hat x', '\\left ( x \\right )', '\\text {heat}']) assert.ok(tex(`\\ce{A ->[${src}] B}`), src);
  // A word of small letters inside maths or braces is theirs.
  assert.equal(label('at $x in y$'), `\\text{at}\\ ${app.ceToTex('$x in y$')}`);
  assert.equal(label('\\text{at room temp}'), '\\text{at room temp}');
});

test('\\underset keeps its label under an operator, in a line too', () => {
  assert.match(tex('\\underset{x}{\\operatorname*{argmax}} f(x)'), /<munder><mrow><mo[^>]* movablelimits="false">argmax<\/mo>/);
  assert.match(tex('\\underset{i}{\\sum}'), /<munder><mrow><mo movablelimits="false">∑<\/mo>/);
  assert.match(tex('\\overset{n}{\\mathop{\\sum}}'), /<mover><mrow><mo[^>]* movablelimits="false">∑<\/mo>/);
  // A relation, and anything more than one operator, is left alone.
  assert.match(tex('\\overset{!}{=}'), /<mover><mrow><mo>=<\/mo><\/mrow>/);
  assert.match(tex('\\underset{a}{x+y}'), /<munder><mrow><mi>x<\/mi><mo>\+<\/mo>/);
});

test('\\pdv does not split at a comma inside named brackets', () => {
  assert.equal(body('\\pdv{f}{\\langle x, y \\rangle}'), body('\\frac{\\partial f}{\\partial \\langle x, y \\rangle}'));
  assert.equal(body('\\pdv{f}{\\lbrace x, y \\rbrace}'), body('\\frac{\\partial f}{\\partial \\lbrace x, y \\rbrace}'));
  assert.equal(body('\\pdv{f}{x,y}'), body('\\frac{\\partial^{2} f}{\\partial x\\,\\partial y}'));
});

test('mhchem: a label is words split at spaces outside braces and maths', () => {
  assert.equal(app.ceToTex('A ->[cat. \\Delta] B'), '\\mathrm{A} \\xrightarrow{\\text{cat.}\\ \\Delta} \\mathrm{B}');
  assert.equal(app.ceToTex('A ->[in \\ce{THF}] B'), '\\mathrm{A} \\xrightarrow{\\text{in}\\ \\ce{THF}} \\mathrm{B}');
  assert.equal(app.ceToTex('A ->[high $T$] B'), '\\mathrm{A} \\xrightarrow{\\text{high}\\ {T}} \\mathrm{B}');
  assert.equal(app.ceToTex('A ->[at \\pu{200 °C}] B'), '\\mathrm{A} \\xrightarrow{\\text{at}\\ \\pu{200 °C}} \\mathrm{B}');
  assert.equal(app.ceToTex('A ->[$T > 0$, heat] B'), '\\mathrm{A} \\xrightarrow{{T > 0},\\ \\text{heat}} \\mathrm{B}');
});
