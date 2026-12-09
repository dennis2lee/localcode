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
  assert.match(body('\\Set{x | x > 0}'), /\{.*<mo fence="true" form="infix" stretchy="true">\|<\/mo>.*\}/);
  assert.match(body('\\vb{F} = q\\vb{v}\\cross\\vb{B}'), /<mo class="tex-bold"[^>]*>×<\/mo>/);
  assert.match(body('\\grad f'), /<mi>𝛁<\/mi>/);
  assert.match(body('\\comm{A}{B}'), /\[.*,.*\]/);
});

test('mhchem: formulas, charges, states, arrows, isotopes and units', () => {
  const ce = app.ceToTex;
  assert.equal(ce('H2O'), '\\mathrm{H}_{2}\\mathrm{O}');
  assert.equal(ce('2H2 + O2 -> 2H2O'), '2\\mathrm{H}_{2} + \\mathrm{O}_{2} \\xrightarrow{} 2\\mathrm{H}_{2}\\mathrm{O}');
  assert.equal(ce('SO4^2-'), '\\mathrm{S}\\mathrm{O}_{4}^{2-}');
  assert.equal(ce('Ca2+'), '\\mathrm{Ca}^{2+}');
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
