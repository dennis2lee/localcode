// Commands js/tex.js defines in TeX, as Temml does: the name, how many
// arguments it takes, and what it expands to, with #1 for the first.
//
// These are the braket package, the physics package Temml ships as an
// extension, the logos, and the commands Temml builds from others. The
// ones whose expansion depends on what follows them (\qty, \dv, \dd,
// \expval, \Braket) are written in js/tex.js instead.

const QWORDS = 'if then else otherwise unless given using assume since let for all even odd integer and or as in'.split(' ');

export const MACROS = {
  // braket
  bra: [1, '\\mathinner{\\langle{#1}\\vert}'],
  ket: [1, '\\mathinner{\\vert{#1}\\rangle}'],
  braket: [1, '\\mathinner{\\langle{#1}\\rangle}'],
  Bra: [1, '\\left\\langle #1\\right\\vert'],
  Ket: [1, '\\left\\vert #1\\right\\rangle'],

  // physics
  abs: [1, '\\left\\lvert #1\\right\\rvert'],
  absolutevalue: [1, '\\left\\lvert #1\\right\\rvert'],
  norm: [1, '\\left\\lVert #1\\right\\rVert'],
  order: [1, '\\mathcal{O}\\left( #1\\right)'],
  pqty: [1, '\\left( #1\\right)'],
  bqty: [1, '\\left[ #1\\right]'],
  Bqty: [1, '\\left\\{ #1\\right\\}'],
  vqty: [1, '\\left\\lvert #1\\right\\rvert'],
  comm: [2, '\\left[ #1, #2\\right]'],
  commutator: [2, '\\left[ #1, #2\\right]'],
  acomm: [2, '\\left\\{ #1, #2\\right\\}'],
  anticommutator: [2, '\\left\\{ #1, #2\\right\\}'],
  pb: [2, '\\left\\{ #1, #2\\right\\}'],
  poissonbracket: [2, '\\left\\{ #1, #2\\right\\}'],
  vb: [1, '\\mathbf{#1}'],
  vectorbold: [1, '\\mathbf{#1}'],
  va: [1, '\\vec{#1}'],
  vectorarrow: [1, '\\vec{#1}'],
  vu: [1, '\\hat{\\mathbf{#1}}'],
  vectorunit: [1, '\\hat{\\mathbf{#1}}'],
  innerproduct: [2, '\\left\\langle #1\\middle\\vert #2\\right\\rangle'],
  ketbra: [2, '\\vert #1\\rangle\\!\\langle #2\\vert'],
  outerproduct: [2, '\\vert #1\\rangle\\!\\langle #2\\vert'],
  dyad: [2, '\\vert #1\\rangle\\!\\langle #2\\vert'],
  op: [2, '\\vert #1\\rangle\\!\\langle #2\\vert'],
  matrixel: [3, '\\left\\langle #1\\middle\\vert #2\\middle\\vert #3\\right\\rangle'],
  mel: [3, '\\left\\langle #1\\middle\\vert #2\\middle\\vert #3\\right\\rangle'],
  matrixelement: [3, '\\left\\langle #1\\middle\\vert #2\\middle\\vert #3\\right\\rangle'],
  eval: [1, '\\left. #1\\right\\vert'],
  evaluated: [1, '\\left. #1\\right\\vert'],
  qq: [1, '\\quad\\text{#1}\\quad'],
  qqtext: [1, '\\quad\\text{#1}\\quad'],
  qc: [0, ',\\quad'],
  qcomma: [0, ',\\quad'],
  qcc: [0, '\\quad\\text{c.c.}\\quad'],
  laplacian: [0, '\\nabla^2'],
  pv: [0, '\\mathcal{P}'],
  principalvalue: [0, '\\mathcal{P}'],
  PV: [0, '\\operatorname{P.V.}'],
  var: [0, '\\delta'],
  variation: [0, '\\delta'],

  // Temml's own
  angln: [0, '\\angl{n}'],
  pod: [1, '\\mkern18mu(#1)'],
  varinjlim: [0, '\\mathop{\\underrightarrow{\\mathrm{lim}}}'],
  varprojlim: [0, '\\mathop{\\underleftarrow{\\mathrm{lim}}}'],
  varliminf: [0, '\\mathop{\\underline{\\mathrm{lim}}}'],
  varlimsup: [0, '\\mathop{\\overline{\\mathrm{lim}}}'],
  operatornamewithlimits: [1, '\\operatorname*{#1}'],
  idotsint: [0, '\\int\\!\\cdots\\!\\int'],
  leftmodels: [0, '\\mathrel{⫤}'],
  coh: [0, '\\mathrel{\\overset{\\frown}{\\smile}}'],
  incoh: [0, '\\mathrel{\\overset{\\smile}{\\frown}}'],
  scoh: [0, '\\mathrel{\\frown}'],
  sincoh: [0, '\\mathrel{\\smile}'],
  standardstate: [0, '\\mathord{⦵}'],
  TeX: [0, '\\mathrm{T\\kern-.1667em\\lower.5ex{E}\\kern-.125em X}'],
  LaTeX: [0, '\\mathrm{L\\kern-.36em\\raise.21em{\\scriptstyle A}\\kern-.15em T\\kern-.1667em\\lower.5ex{E}\\kern-.125em X}'],
  Temml: [0, '\\mathrm{T\\kern-.2em\\lower.2em{E}\\kern-.08em M\\kern-.08em\\raise.2em{M}\\kern-.08em L}'],
};
for (const w of QWORDS) MACROS[`q${w}`] = [0, `\\quad\\text{${w}}\\quad`];
