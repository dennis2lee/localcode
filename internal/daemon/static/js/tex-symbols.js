// The names js/tex.js knows, and what each is drawn as.
//
// Data only. The commands are the ones Temml documents
// (https://temml.org/docs/en/supported.html); the characters of the ones
// below the first group were read from the MathML Temml draws for them,
// so a symbol here looks as it does there.

export const GREEK = {
  alpha: 'α', beta: 'β', gamma: 'γ', delta: 'δ', epsilon: 'ϵ', varepsilon: 'ε', zeta: 'ζ',
  eta: 'η', theta: 'θ', vartheta: 'ϑ', iota: 'ι', kappa: 'κ', varkappa: 'ϰ', lambda: 'λ',
  mu: 'μ', nu: 'ν', xi: 'ξ', omicron: 'ο', pi: 'π', varpi: 'ϖ', rho: 'ρ', varrho: 'ϱ',
  sigma: 'σ', varsigma: 'ς', tau: 'τ', upsilon: 'υ', phi: 'ϕ', varphi: 'φ', chi: 'χ',
  psi: 'ψ', omega: 'ω', digamma: 'ϝ',
};
// Upright in TeX. A single-letter <mi> is drawn italic, so these carry
// mathvariant="normal".
export const GREEK_UPPER = {
  Gamma: 'Γ', Delta: 'Δ', Theta: 'Θ', Lambda: 'Λ', Xi: 'Ξ', Pi: 'Π', Sigma: 'Σ',
  Upsilon: 'Υ', Phi: 'Φ', Psi: 'Ψ', Omega: 'Ω',
};

// Ordinary symbols, drawn as <mi>.
export const ORD = {
  infty: '∞', partial: '∂', emptyset: '∅', varnothing: '∅', aleph: 'ℵ', beth: 'ℶ',
  hbar: 'ℏ', hslash: 'ℏ', ell: 'ℓ', wp: '℘', Re: 'ℜ', Im: 'ℑ', imath: 'ı', jmath: 'ȷ',
  top: '⊤', bot: '⊥', angle: '∠', measuredangle: '∡', triangle: '△', square: '□',
  Box: '□', blacksquare: '■', lozenge: '◊', Diamond: '◇', clubsuit: '♣', diamondsuit: '♢',
  heartsuit: '♡', spadesuit: '♠', flat: '♭', natural: '♮', sharp: '♯', prime: '′',
  backprime: '‵', checkmark: '✓', S: '§', P: '¶', degree: '°', surd: '√', mho: '℧',
  complement: '∁', eth: 'ð', forall: '∀', exists: '∃', nexists: '∄', dag: '†', ddag: '‡',
  copyright: '©', pounds: '£', euro: '€', yen: '¥',
  // Dots are ordinary in TeX: drawn as operators they took operator
  // space on both sides, and "+ ⋯ +" came out twice as wide.
  ldots: '…', dots: '…', dotsc: '…', dotso: '…', cdots: '⋯', dotsb: '⋯', dotsm: '⋯',
  dotsi: '⋯', vdots: '⋮', ddots: '⋱', iddots: '⋰',
};
// Upright ordinary symbols that are letters to the italic rule.
export const ORD_UPRIGHT = { nabla: '∇' };

// Operators: binary operators, relations, arrows and punctuation. The
// browser's operator dictionary gives each its spacing.
export const OP = {
  // Binary.
  pm: '±', mp: '∓', times: '×', div: '÷', cdot: '⋅', cdotp: '⋅', centerdot: '⋅', ast: '∗',
  star: '⋆', circ: '∘', bullet: '∙', oplus: '⊕', ominus: '⊖', otimes: '⊗', oslash: '⊘',
  odot: '⊙', cup: '∪', cap: '∩', sqcup: '⊔', sqcap: '⊓', vee: '∨', lor: '∨', wedge: '∧',
  land: '∧', setminus: '∖', smallsetminus: '∖', wr: '≀', amalg: '⨿', dagger: '†',
  ddagger: '‡', uplus: '⊎', diamond: '⋄', bigtriangleup: '△', bigtriangledown: '▽',
  triangleleft: '◃', triangleright: '▹', lhd: '⊲', rhd: '⊳', unlhd: '⊴', unrhd: '⊵',
  bigcirc: '◯', dotplus: '∔', ltimes: '⋉', rtimes: '⋊', neg: '¬', lnot: '¬',
  // Relations.
  le: '≤', leq: '≤', ge: '≥', geq: '≥', leqslant: '⩽', geqslant: '⩾', ne: '≠', neq: '≠',
  ll: '≪', gg: '≫', lll: '⋘', ggg: '⋙', approx: '≈', approxeq: '≊', sim: '∼', simeq: '≃',
  cong: '≅', equiv: '≡', propto: '∝', prec: '≺', succ: '≻', preceq: '⪯', succeq: '⪰',
  subset: '⊂', supset: '⊃', subseteq: '⊆', supseteq: '⊇', subsetneq: '⊊', supsetneq: '⊋',
  sqsubset: '⊏', sqsupset: '⊐', sqsubseteq: '⊑', sqsupseteq: '⊒', in: '∈', ni: '∋',
  owns: '∋', notin: '∉', perp: '⊥', parallel: '∥', nparallel: '∦', mid: '∣', nmid: '∤',
  models: '⊨', vdash: '⊢', dashv: '⊣', vDash: '⊨', asymp: '≍', doteq: '≐', triangleq: '≜',
  coloneqq: '≔', eqqcolon: '≕', bowtie: '⋈', smile: '⌣', frown: '⌢', lesssim: '≲',
  gtrsim: '≳', lessgtr: '≶', gtrless: '≷', nless: '≮', ngtr: '≯', nleq: '≰', ngeq: '≱',
  nsim: '≁', ncong: '≇', nequiv: '≢', nsubseteq: '⊈', nsupseteq: '⊉', because: '∵',
  therefore: '∴', approxident: '≋', eqsim: '≂', backsim: '∽',
  // Arrows.
  gets: '←', to: '→', leftarrow: '←', rightarrow: '→', Leftarrow: '⇐', Rightarrow: '⇒',
  leftrightarrow: '↔', Leftrightarrow: '⇔', longleftarrow: '⟵', longrightarrow: '⟶',
  Longleftarrow: '⟸', Longrightarrow: '⟹', longleftrightarrow: '⟷', Longleftrightarrow: '⟺',
  implies: '⟹', impliedby: '⟸', iff: '⟺', mapsto: '↦', longmapsto: '⟼',
  hookrightarrow: '↪', hookleftarrow: '↩', uparrow: '↑', downarrow: '↓', updownarrow: '↕',
  Uparrow: '⇑', Downarrow: '⇓', Updownarrow: '⇕', nearrow: '↗', searrow: '↘',
  swarrow: '↙', nwarrow: '↖', leadsto: '⇝', rightsquigarrow: '⇝', rightharpoonup: '⇀',
  rightharpoondown: '⇁', leftharpoonup: '↼', leftharpoondown: '↽', rightleftharpoons: '⇌',
  leftrightharpoons: '⇋', rightrightarrows: '⇉', leftleftarrows: '⇇',
  twoheadrightarrow: '↠', circlearrowleft: '↺', circlearrowright: '↻', nrightarrow: '↛',
  nleftarrow: '↚', nRightarrow: '⇏', nLeftarrow: '⇍', nLeftrightarrow: '⇎',
  nleftrightarrow: '↮',
};

// \not before these is the negated character itself.
export const NOT = {
  '=': '≠', '<': '≮', '>': '≯', in: '∉', ni: '∌', subset: '⊄', supset: '⊅', subseteq: '⊈',
  supseteq: '⊉', equiv: '≢', sim: '≁', simeq: '≄', approx: '≉', cong: '≇', le: '≰',
  leq: '≰', ge: '≱', geq: '≱', mid: '∤', parallel: '∦', exists: '∄', prec: '⊀', succ: '⊁',
};

// Big operators: limits below and above in a display, beside inline.
export const BIGOP = {
  sum: '∑', prod: '∏', coprod: '∐', bigcup: '⋃', bigcap: '⋂', bigsqcup: '⨆', bigvee: '⋁',
  bigwedge: '⋀', bigoplus: '⨁', bigotimes: '⨂', bigodot: '⨀', biguplus: '⨄',
};
// Integrals: limits beside, unless \limits says otherwise.
export const INTOP = {
  int: '∫', intop: '∫', iint: '∬', iiint: '∭', iiiint: '⨌', oint: '∮', oiint: '∯', oiiint: '∰',
};

// Functions drawn upright: \sin x. The second set takes its subscript
// below in a display: \lim_{x \to 0}.
export const FUNCS = new Set('arccos arcsin arctan arg cos cosh cot coth csc deg dim exp hom ker lg ln log sec sin sinh tan tanh sgn'.split(' '));
export const LIMFUNCS = { lim: 'lim', limsup: 'lim sup', liminf: 'lim inf', max: 'max', min: 'min', sup: 'sup', inf: 'inf', det: 'det', gcd: 'gcd', Pr: 'Pr', argmax: 'arg max', argmin: 'arg min' };

// Delimiters: what may follow \left, \right and \big.
export const DELIM = {
  '(': '(', ')': ')', '[': '[', ']': ']', '|': '|', '/': '/', '<': '⟨', '>': '⟩',
  '\\{': '{', '\\}': '}', '\\|': '‖', '\\lbrace': '{', '\\rbrace': '}', '\\lbrack': '[',
  '\\rbrack': ']', '\\langle': '⟨', '\\rangle': '⟩', '\\lvert': '|', '\\rvert': '|',
  '\\vert': '|', '\\lVert': '‖', '\\rVert': '‖', '\\Vert': '‖', '\\lfloor': '⌊',
  '\\rfloor': '⌋', '\\lceil': '⌈', '\\rceil': '⌉', '\\lgroup': '⟮', '\\rgroup': '⟯',
  '\\llbracket': '⟦', '\\rrbracket': '⟧', '\\backslash': '\\', '\\uparrow': '↑',
  '\\downarrow': '↓', '\\updownarrow': '↕', '\\Uparrow': '⇑', '\\Downarrow': '⇓',
};
export const OPENING = new Set(['(', '[', '{', '⟨', '⌊', '⌈', '⟮', '⟦']);
export const CLOSING = new Set([')', ']', '}', '⟩', '⌋', '⌉', '⟯', '⟧']);

// \big and friends, in em: the sizes KaTeX and Temml use.
export const BIG = { big: 1.2, Big: 1.623, bigg: 2.047, Bigg: 2.47 };

// Spacing, in em. The negative ones are taken out: MathML Core has no
// negative space, and the formula reads the same without it.
export const SPACE = {
  ',': 0.1667, ':': 0.2222, '>': 0.2222, ';': 0.2778, ' ': 0.3333, thinspace: 0.1667,
  medspace: 0.2222, thickspace: 0.2778, enspace: 0.5, quad: 1, qquad: 2, space: 0.3333,
  nobreakspace: 0.3333,
};

// Accents, over and under, as [character, stretches]. \overline and
// \underline are drawn as a border instead: the stretched line
// characters depend on the font having stretched forms of them.
export const OVER = {
  hat: ['^', false], widehat: ['^', true], check: ['ˇ', false], widecheck: ['ˇ', true],
  tilde: ['~', false], widetilde: ['~', true], acute: ['´', false], grave: ['`', false],
  dot: ['˙', false], ddot: ['¨', false], breve: ['˘', false], bar: ['¯', false],
  vec: ['→', false], mathring: ['˚', false], overrightarrow: ['→', true],
  overleftarrow: ['←', true], overleftrightarrow: ['↔', true], overbrace: ['⏞', true],
};
export const UNDER = {
  underrightarrow: ['→', true], underleftarrow: ['←', true],
  underleftrightarrow: ['↔', true], underbrace: ['⏟', true],
};
// Stretchy arrows with a label: \xrightarrow[below]{above}.
export const XARROW = {
  xrightarrow: '→', xleftarrow: '←', xRightarrow: '⇒', xLeftarrow: '⇐',
  xleftrightarrow: '↔', xLeftrightarrow: '⇔', xmapsto: '↦', xhookrightarrow: '↪',
  xhookleftarrow: '↩', xlongequal: '=',
};

// Font commands. Each is a Unicode mathematical alphabet, since MathML
// Core draws mathvariant="normal" and nothing else.
export const FONT = {
  mathrm: 'normal', mathup: 'normal', mathnormal: 'italic', mathit: 'italic',
  mathbf: 'bold', boldsymbol: 'bold-italic', bm: 'bold-italic', mathbfit: 'bold-italic',
  mathbb: 'double-struck', Bbb: 'double-struck', mathcal: 'script', mathscr: 'script',
  mathfrak: 'fraktur', mathsf: 'sans-serif', mathbfsf: 'bold-sans-serif', mathtt: 'monospace',
};
// [first capital, first small letter, first digit, the letters that were
// encoded earlier and sit elsewhere]. These are the Unicode code points
// of the Mathematical Alphanumeric Symbols block.
export const ALPHABET = {
  bold: [0x1D400, 0x1D41A, 0x1D7CE, {}],
  italic: [0x1D434, 0x1D44E, 0, { h: 0x210E }],
  'bold-italic': [0x1D468, 0x1D482, 0, {}],
  script: [0x1D49C, 0x1D4B6, 0, { B: 0x212C, E: 0x2130, F: 0x2131, H: 0x210B, I: 0x2110, L: 0x2112, M: 0x2133, R: 0x211B, e: 0x212F, g: 0x210A, o: 0x2134 }],
  fraktur: [0x1D504, 0x1D51E, 0, { C: 0x212D, H: 0x210C, I: 0x2111, R: 0x211C, Z: 0x2128 }],
  'double-struck': [0x1D538, 0x1D552, 0x1D7D8, { C: 0x2102, H: 0x210D, N: 0x2115, P: 0x2119, Q: 0x211A, R: 0x211D, Z: 0x2124 }],
  'sans-serif': [0x1D5A0, 0x1D5BA, 0x1D7E2, {}],
  'bold-sans-serif': [0x1D5D4, 0x1D5EE, 0x1D7EC, {}],
  monospace: [0x1D670, 0x1D68A, 0x1D7F6, {}],
};
// Greek in the bold and italic alphabets: [first capital, first small].
// The capitals run Α to Ω with ϴ in the gap at U+03A2, then ∇; the small
// letters run α to ω, then ∂ ϵ ϑ ϰ ϕ ϱ ϖ.
export const GREEK_ALPHABET = {
  bold: [0x1D6A8, 0x1D6C2], italic: [0x1D6E2, 0x1D6FC], 'bold-italic': [0x1D71C, 0x1D736],
};
export const GREEK_SMALL_TAIL = ['∂', 'ϵ', 'ϑ', 'ϰ', 'ϕ', 'ϱ', 'ϖ'];


// --- Symbols and colours read from what Temml draws ---

export const ORD_MORE = {
  varGamma: '𝛤', varDelta: '𝛥', varTheta: '𝛩', varLambda: '𝛬', varXi: '𝛯', varPi: '𝛱',
  varSigma: '𝛴', varUpsilon: '𝛶', varPhi: '𝛷', varPsi: '𝛹', varOmega: '𝛺', Coppa: 'Ϙ', coppa: 'ϙ',
  Koppa: 'Ϟ', koppa: 'ϟ', Sampi: 'Ϡ', sampi: 'ϡ', Stigma: 'Ϛ', stigma: 'ϛ', varcoppa: 'ϙ',
  Game: '⅁', Finv: 'Ⅎ', Bbbk: '𝕜', gimel: 'ℷ', daleth: 'ℸ', Angstrom: 'Å', alef: 'ℵ', Complex: 'ℂ',
  natnums: 'ℕ', real: 'ℜ', weierp: '℘', alefsym: 'ℵ', image: 'ℑ', R: 'ℝ', reals: 'ℝ',
  thetasym: 'ϑ', cnums: 'ℂ', N: 'ℕ', Reals: 'ℝ', Z: 'ℤ', QED: '∎', lightning: '↯', oc: '!',
  wn: '?', shpos: '↓', shneg: '↑', shift: '↕', exist: '∃', empty: '∅', ballotx: '✗',
  mathellipsis: '…', lq: '‘', sphericalangle: '∢', triangledown: '▽', Bot: '⫫', cent: '¢',
  mathsterling: '£', blacktriangle: '▲', blacktriangledown: '▼', blacklozenge: '⧫', bigstar: '★',
  diagdown: '╲', maltese: '✠', diagup: '╱', varclubsuit: '♧', vardiamondsuit: '♦',
  varheartsuit: '♥', circledR: '®', varspadesuit: '♤', circledS: 'Ⓢ', female: '♀', male: '♂',
  astrosun: '☉', sun: '☼', leftmoon: '☾', rightmoon: '☽', Earth: '⊕', smiley: '☺', diameter: '⌀',
  permil: '‰', clubs: '♣', hearts: '♡', diamonds: '♢', spades: '♠', infin: '∞', DH: 'Ð', dh: 'ð',
  DJ: 'Đ', dj: 'đ', L: 'Ł', l: 'ł', NG: 'Ŋ', ng: 'ŋ', TH: 'Þ',
};
export const OP_MORE = {
  notni: '∌', strictif: '⥽', strictfi: '⥼', with: '&', parr: '⅋', invamp: '⅋', Perp: '⫫',
  multimapboth: '⧟', multimapinv: '⟜', isin: '∈', sub: '⊂', closedvarcap: '⩍', sslash: '⫽',
  closedvarcup: '⩌', threedotcolon: '⫶', Cup: '⋓', minusdot: '⨪', minusfdots: '⨫', twocaps: '⩋',
  cupovercap: '⩆', minusrdots: '⨬', twocups: '⩊', And: '&', curlyvee: '⋎', typecolon: '⦂',
  curlywedge: '⋏', barcap: '⩃', barcup: '⩂', divideontimes: '⋇', Nor: '⊽', dotminus: '∸', Vee: '⩔',
  barwedge: '⊼', doublebarvee: '⩢', veebar: '⊻', doublebarwedge: '⩞', rightouterjoin: '⟖',
  veedot: '⟇', fullouterjoin: '⟗', rightthreetimes: '⋌', veedoublebar: '⩣', Cap: '⋒', gtrdot: '⋗',
  veeonvee: '⩖', intercal: '⊺', Wedge: '⩓', capbarcup: '⩈', interleave: '⫴', shuffle: '⧢',
  capdot: '⩀', invlazys: '∾', wedgebar: '⩟', capovercup: '⩇', leftthreetimes: '⋋', smashtimes: '⨳',
  wedgedot: '⟑', leftouterjoin: '⟕', wedgedoublebar: '⩠', Sqcap: '⩎', wedgeonwedge: '⩕',
  lessdot: '⋖', Sqcup: '⩏', plusmn: '±', circledvert: '⦶', blackhourglass: '⧗', circlehbar: '⦵',
  operp: '⦹', boxast: '⧆', concavediamond: '⟡', boxbox: '⧈', concavediamondtickleft: '⟢',
  boxcircle: '⧇', concavediamondtickright: '⟣', boxdot: '⊡', Otimes: '⨷', boxminus: '⊟',
  hourglass: '⧖', otimeshat: '⨶', boxplus: '⊞', lozengeminus: '⟠', boxslash: '⧄', obar: '⌽',
  boxtimes: '⊠', obslash: '⦸', triangleminus: '⨺', circledast: '⊛', odiv: '⨸', triangleplus: '⨹',
  circledcirc: '⊚', triangletimes: '⨻', circleddash: '⊝', ogreaterthan: '⧁',
  whitesquaretickleft: '⟤', circledequal: '⊜', olessthan: '⧀', whitesquaretickright: '⟥',
  circledparallel: '⦷', eqcirc: '≖', eqcolon: '∹', Eqcolon: '−∷', Eqqcolon: '=∷', llless: '⋘',
  eqdef: '≝', lt: '<', stareq: '≛', measeq: '≞', Subset: '⋐', arceq: '≘', eqslantgtr: '⪖',
  eqslantless: '⪕', backcong: '≌', multimap: '⊸', subseteqq: '⫅', backepsilon: '∍',
  fallingdotseq: '≒', succapprox: '⪸', backsimeq: '⋍', origof: '⊶', succcurlyeq: '≽', between: '≬',
  bumpeq: '≏', geqq: '≧', succsim: '≿', Bumpeq: '≎', Supset: '⋑', circeq: '≗', pitchfork: '⋔',
  gggtr: '⋙', supseteqq: '⫆', Colonapprox: '∷≈', gt: '>', precapprox: '⪷', thickapprox: '≈',
  gtrapprox: '⪆', preccurlyeq: '≼', thicksim: '∼', Coloneq: '∷−', gtreqless: '⋛',
  trianglelefteq: '⊴', gtreqqless: '⪌', precsim: '≾', Coloneqq: '⩴', trianglerighteq: '⊵',
  questeq: '≟', varpropto: '∝', imageof: '⊷', vartriangle: '△', risingdotseq: '≓',
  vartriangleleft: '⊲', curlyeqprec: '⋞', vartriangleright: '⊳', curlyeqsucc: '⋟', shortmid: '∣',
  shortparallel: '∥', dblcolon: '∷', leqq: '≦', Vdash: '⊩', VDash: '⊫', Doteq: '≑',
  lessapprox: '⪅', Vvdash: '⊪', doteqdot: '≑', lesseqgtr: '⋚', smallfrown: '⌢', veeeq: '≚',
  eqeq: '⩵', lesseqqgtr: '⪋', smallsmile: '⌣', wedgeq: '≙', sube: '⊆', supe: '⊇', gnapprox: '⪊',
  ngeqslant: '≱', nsubset: '⊄', nVdash: '⊮', gneq: '⪈', precnapprox: '⪹', gneqq: '≩',
  nsubseteqq: '⊈', precneqq: '⪵', gnsim: '⋧', nleqq: '≰', nsucc: '⊁', precnsim: '⋨',
  gvertneqq: '≩︀', nleqslant: '≰', nsucceq: '⋡', lnapprox: '⪉', nsupset: '⊅', subsetneqq: '⫋',
  lneq: '⪇', succnapprox: '⪺', lneqq: '≨', nsupseteqq: '⊉', succneqq: '⪶', lnsim: '⋦',
  ntriangleleft: '⋪', succnsim: '⋩', lvertneqq: '≨︀', ntrianglelefteq: '⋬', nprec: '⊀',
  ntriangleright: '⋫', supsetneqq: '⫌', npreceq: '⋠', ntrianglerighteq: '⋭', varsubsetneq: '⊊︀',
  nshortmid: '∤', nvdash: '⊬', varsubsetneqq: '⫋︀', nshortparallel: '∦', nvDash: '⊭',
  varsupsetneq: '⊋', ngeqq: '≱', nVDash: '⊯', varsupsetneqq: '⫌︀', restriction: '↾',
  leftrightarrows: '⇆', curvearrowleft: '↶', curvearrowright: '↷', leftrightsquigarrow: '↭',
  rightarrowtail: '↣', dashleftarrow: '⇠', Lleftarrow: '⇚', dashrightarrow: '⇢',
  rightleftarrows: '⇄', downdownarrows: '⇊', downharpoonleft: '⇃', downharpoonright: '⇂',
  Rrightarrow: '⇛', Rsh: '↱', looparrowleft: '↫', looparrowright: '↬', Lsh: '↰', mapsfrom: '↤',
  twoheadleftarrow: '↞', leftarrowtail: '↢', upharpoonleft: '↿', upharpoonright: '↾',
  upuparrows: '⇈', Darr: '⇓', Harr: '⇔', Larr: '⇐', Lrarr: '⇔', Rarr: '⇒', Uarr: '⇑', dArr: '⇓',
  hArr: '⇔', lArr: '⇐', lrArr: '⇔', rArr: '⇒', uArr: '⇑', darr: '↓', harr: '↔', larr: '←',
  lrarr: '↔', rarr: '→', uarr: '↑', sdot: '⋅', blacktriangleleft: '◀', blacktriangleright: '▶',
  bull: '∙', Dagger: '‡', barvee: '⊽', coloncolon: '∷', coloncolonapprox: '∷≈',
  coloncolonequals: '⩴', coloncolonminus: '∷−', doublecap: '⋒', doublecup: '⋓', eqeqeq: '⩶',
  equalscolon: '≕', equalscoloncolon: '=∷', Join: '⋈', minuscolon: '∹', minuscoloncolon: '−∷',
  Nand: '⊼', upand: '⅋', Xor: '⊻',
};
export const BIGOP_MORE = {
  bigcupplus: '⨄', bigcupdot: '⨃', bigsqcap: '⨅', bigdoublevee: '⨇', bigtimes: '⨉',
  bigdoublewedge: '⨈',
};
export const INTOP_MORE = {
  intcap: '⨙', varointclockwise: '∲', pointint: '⨕', rppolint: '⨒', scpolint: '⨓', intlarhk: '⨗',
  sqint: '⨖', intx: '⨘', intbar: '⨍', intBar: '⨎', fint: '⨏', intcup: '⨚', intclockwise: '∱',
};
export const COLOR_NAMES = {
  Apricot: '#ffb484', ForestGreen: '#089c54', olive: '#7f7f00', RoyalPurple: '#683c9c',
  Aquamarine: '#08b4bc', Fuchsia: '#90348c', OliveGreen: '#407c34', RubineRed: '#f0047c',
  Bittersweet: '#c84c14', Goldenrod: '#ffdc44', orange: '#ff8000', Salmon: '#f8948c',
  blue: '#0000ff', gray: '#808080', Orange: '#f8843c', SeaGreen: '#30bc9c', Blue: '#303494',
  Gray: '#98949c', OrangeRed: '#f0145c', Sepia: '#701404', BlueGreen: '#08b4bc', green: '#00ff00',
  Orchid: '#b074ac', SkyBlue: '#48c4dc', BlueViolet: '#503c94', Green: '#08a44c', Peach: '#f8945c',
  SpringGreen: '#c8dc64', BrickRed: '#b8341c', GreenYellow: '#e0e474', Periwinkle: '#8074bc',
  Tan: '#e09c74', brown: '#bf8040', JungleGreen: '#08ac9c', PineGreen: '#088c74', teal: '#007f7f',
  Brown: '#802404', Lavender: '#f89cc4', pink: '#ff7f7f', TealBlue: '#08acb4',
  BurntOrange: '#f8941c', lightgray: '#c0c0c0', Plum: '#98248c', Thistle: '#d884b4',
  CadetBlue: '#78749c', lime: '#bfff00', ProcessBlue: '#08b4ec', Turquoise: '#08b4cc',
  CarnationPink: '#f884b4', LimeGreen: '#90c43c', purple: '#bf0040', violet: '#800080',
  Cerulean: '#08a4e4', magenta: '#ff00ff', Purple: '#a0449c', Violet: '#60449c',
  CornflowerBlue: '#40ace4', Magenta: '#f0048c', RawSienna: '#983c04', VioletRed: '#f054a4',
  cyan: '#00ffff', Mahogany: '#b0341c', red: '#ff0000', WildStrawberry: '#f0246c', Cyan: '#08acec',
  Maroon: '#b03434', Red: '#f01c24', yellow: '#ffff00', Dandelion: '#ffbc44', Melon: '#f89c7c',
  RedOrange: '#f86434', Yellow: '#fff404', darkgray: '#404040', MidnightBlue: '#086494',
  RedViolet: '#a0246c', YellowGreen: '#98cc6c', DarkOrchid: '#a8548c', Mulberry: '#b03c94',
  Rhodamine: '#f0549c', YellowOrange: '#ffa41c', Emerald: '#08ac9c', NavyBlue: '#086cbc',
};

// --- Beyond the tables above: the rest of what Temml documents ---

// Capital Greek letters that look like Latin ones, and the upright small
// Greek letters of the upgreek package.
export const GREEK_UPPER_LATIN = {
  Alpha: 'Α', Beta: 'Β', Epsilon: 'Ε', Zeta: 'Ζ', Eta: 'Η', Iota: 'Ι', Kappa: 'Κ', Mu: 'Μ',
  Nu: 'Ν', Omicron: 'Ο', Rho: 'Ρ', Tau: 'Τ', Chi: 'Χ',
};
export const UPGREEK = {
  upalpha: 'α', upbeta: 'β', upgamma: 'γ', updelta: 'δ', upepsilon: 'ϵ', upvarepsilon: 'ε',
  upzeta: 'ζ', upeta: 'η', uptheta: 'θ', upvartheta: 'ϑ', upiota: 'ι', upkappa: 'κ',
  uplambda: 'λ', upmu: 'μ', upnu: 'ν', upxi: 'ξ', upomicron: 'ο', uppi: 'π', upvarpi: 'ϖ',
  uprho: 'ρ', upvarrho: 'ϱ', upsigma: 'σ', upvarsigma: 'ς', uptau: 'τ', upupsilon: 'υ',
  upphi: 'ϕ', upvarphi: 'φ', upchi: 'χ', uppsi: 'ψ', upomega: 'ω',
};

// Delimiters that \left, \right and \big take besides those in DELIM.
export const DELIM_MORE = {
  '\\lparen': '(', '\\rparen': ')', '\\lang': '⟨', '\\rang': '⟩', '\\lt': '⟨', '\\gt': '⟩',
  '\\lBrace': '⦃', '\\rBrace': '⦄', '\\lAngle': '⟪', '\\rAngle': '⟫', '\\llangle': '⦉',
  '\\rrangle': '⦊', '\\llparenthesis': '⦇', '\\rrparenthesis': '⦈', '\\ulcorner': '⌜',
  '\\urcorner': '⌝', '\\llcorner': '⌞', '\\lrcorner': '⌟', '\\lmoustache': '⎰',
  '\\rmoustache': '⎱', '\\Updownarrow': '⇕', '\\arrowvert': '⏐', '\\Arrowvert': '‖',
  '\\bracevert': '⎪', '\\verts': '|', '\\Verts': '‖',
};
export const OPENING_MORE = ['⟪', '⦃', '⦇', '⦉', '⌜', '⌞', '⎰'];
export const CLOSING_MORE = ['⟫', '⦄', '⦈', '⦊', '⌝', '⌟', '⎱'];

// Accents Temml has that the tables above do not: [character, stretches].
export const OVER_MORE = {
  Overrightarrow: ['⇒', true], overleftharpoon: ['↼', true], overrightharpoon: ['⇀', true],
  overgroup: ['⏠', true], wideparen: ['⏜', true], overparen: ['⏜', true],
  dddot: ['⋯', false], ddddot: ['····', false], overlinesegment: ['⟷', true],
};
export const UNDER_MORE = {
  utilde: ['~', true], undergroup: ['⏡', true], underparen: ['⏝', true],
  underlinesegment: ['⟷', true],
};
// Braces and brackets: their label goes under or over them, as a limit.
export const BRACES = {
  overbrace: ['⏞', 'mover'], underbrace: ['⏟', 'munder'], overbracket: ['⎴', 'mover'],
  underbracket: ['⎵', 'munder'],
};

export const XARROW_MORE = {
  xtwoheadrightarrow: '↠', xtwoheadleftarrow: '↞', xtofrom: '⇄', xrightleftharpoons: '⇌',
  xleftrightharpoons: '⇋', xrightharpoonup: '⇀', xrightharpoondown: '⇁', xleftharpoonup: '↼',
  xleftharpoondown: '↽', xrightleftarrows: '⇄', xleftrightarrows: '⇆', xLongleftrightarrow: '⟺',
};

export const FONT_MORE = {
  frak: 'fraktur', bold: 'bold', Bbb: 'double-struck', mathsfit: 'sans-serif-italic',
  mathbfsfit: 'bold-sans-serif-italic', mathsfbfit: 'bold-sans-serif-italic',
  mathbfcal: 'bold-script', mathbfscr: 'bold-script', mathbffrak: 'bold-fraktur',
  mathsfbf: 'bold-sans-serif', mathbfup: 'bold', mathbb: 'double-struck',
};
// Old-style font switches: {\bf x} sets the rest of the group.
export const FONT_SWITCH = {
  rm: 'normal', bf: 'bold', it: 'italic', sf: 'sans-serif', tt: 'monospace', cal: 'script',
  mit: 'italic', em: 'italic',
};
export const ALPHABET_MORE = {
  'sans-serif-italic': [0x1D608, 0x1D622, 0, {}],
  'bold-sans-serif-italic': [0x1D63C, 0x1D656, 0, {}],
  'bold-script': [0x1D4D0, 0x1D4EA, 0, {}],
  'bold-fraktur': [0x1D56C, 0x1D586, 0, {}],
};
export const GREEK_ALPHABET_MORE = {
  'bold-sans-serif': [0x1D756, 0x1D770], 'bold-sans-serif-italic': [0x1D790, 0x1D7AA],
};

// Size switches, as the mathsize of the rest of the group.
export const SIZES = {
  tiny: '0.5em', Tiny: '0.6em', scriptsize: '0.7em', footnotesize: '0.8em', small: '0.9em',
  normalsize: '1em', large: '1.2em', Large: '1.44em', LARGE: '1.728em', huge: '2.074em',
  Huge: '2.488em', sixptsize: '0.6em',
};

// \mathbin and its kind: [kind, space before, space after], in em.
export const MATHCLASS = {
  mathord: ['ord', 0, 0], mathopen: ['open', 0, 0], mathclose: ['close', 0, 0],
  mathpunct: ['op', 0, 0.1667], mathbin: ['op', 0.2222, 0.2222], mathrel: ['op', 0.2778, 0.2778],
  mathinner: ['ord', 0, 0],
};

// Text-mode commands: \text{...} and the commands that set its style.
export const TEXT = {
  text: '', textnormal: '', textup: '', textmd: '', mbox: '', hbox: '', textrm: '', vbox: '',
  textbf: 'tex-bf', textit: 'tex-it', emph: 'tex-it', textsl: 'tex-it', textsf: 'tex-sf',
  texttt: 'tex-tt', textsc: 'sc', sout: 'tex-sout',
};
// Inside \text: the commands that are a character.
export const TEXT_CHARS = {
  textbackslash: '\\', ldots: '…', dots: '…', textendash: '–', textemdash: '—',
  quad: ' ', qquad: '  ', textdegree: '°', textasciitilde: '~',
  textasciicircum: '^', textbar: '|', textless: '<', textgreater: '>', S: '§', sect: '§', P: '¶',
  textdollar: '$', textsterling: '£', pounds: '£', texteuro: '€', euro: '€', textyen: '¥',
  textbullet: '•', textdagger: '†', dag: '†', textdaggerdbl: '‡', ddag: '‡',
  textquoteleft: '‘', textquoteright: '’', lq: '‘', rq: '’', textquotedblleft: '“',
  textquotedblright: '”', textunderscore: '_', textvisiblespace: '␣', textregistered: '®',
  copyright: '©', textcopyright: '©', textellipsis: '…', textbraceleft: '{',
  textbraceright: '}', textbardbl: '‖', textperthousand: '‰', textcent: '¢',
  ss: 'ß', ae: 'æ', AE: 'Æ', oe: 'œ', OE: 'Œ', aa: 'å', AA: 'Å', o: 'ø', O: 'Ø', i: 'ı',
  j: 'ȷ', l: 'ł', L: 'Ł', dh: 'ð', DH: 'Ð', th: 'þ', TH: 'Þ', dj: 'đ', DJ: 'Đ', ng: 'ŋ',
  NG: 'Ŋ', space: ' ', nobreakspace: ' ', enspace: ' ', thinspace: ' ', TeX: 'TeX',
  LaTeX: 'LaTeX',
};
// Text accents: the combining character each puts on the next letter.
export const TEXT_ACCENTS = {
  '\'': '́', '`': '̀', '^': '̂', '"': '̈', '~': '̃', '=': '̄',
  '.': '̇', H: '̋', v: '̌', u: '̆', r: '̊', c: '̧', k: '̨',
  b: '̱', d: '̣', t: '͡',
};
// \textsc: Temml writes the small capital letters.
export const SMALL_CAPS = {
  a: 'ᴀ', b: 'ʙ', c: 'ᴄ', d: 'ᴅ', e: 'ᴇ', f: 'ꜰ', g: 'ɢ', h: 'ʜ', i: 'ɪ', j: 'ᴊ', k: 'ᴋ',
  l: 'ʟ', m: 'ᴍ', n: 'ɴ', o: 'ᴏ', p: 'ᴘ', q: 'ǫ', r: 'ʀ', s: 'ꜱ', t: 'ᴛ', u: 'ᴜ', v: 'ᴠ',
  w: 'ᴡ', y: 'ʏ', z: 'ᴢ',
};

// Functions Temml draws upright besides those in FUNCS and LIMFUNCS.
export const FUNCS_MORE = 'arctg arcctg ch cosec cotg cth ctg sh tg th erf Tr tr rank Res'.split(' ');
export const LIMFUNCS_MORE = { plim: 'plim', injlim: 'inj lim', projlim: 'proj lim' };

// The colon relations of mathtools and colonequals.
export const COLONS = {
  ratio: '∶', vcentcolon: '∶', colonapprox: '∶≈', Colonapprox: '∷≈', colonsim: '∶∼',
  Colonsim: '∷∼', colonminus: '∶−', Colonminus: '∷−', coloneq: '∶−', Coloneq: '∷−',
  colonequals: '≔', coloncolonsim: '∷∼', approxcolon: '≈∶', approxcoloncolon: '≈∷',
  simcolon: '∼∶', simcoloncolon: '∼∷',
};
