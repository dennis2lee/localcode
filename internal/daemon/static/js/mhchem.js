// mhchem's \ce and \pu, turned into the TeX js/tex.js draws.
//
// \ce{2H2 + O2 -> 2H2O} is how a model writes a reaction: element
// symbols upright, the digits after them as subscripts, a charge at the
// end of a formula as a superscript, arrows with what goes over them in
// brackets. This reads that notation and writes the TeX for it, which
// tex.js then parses like any other formula. It reads the forms mhchem
// documents for formulas, charges, states, coefficients, isotopes,
// bonds, adducts and arrows; it does not read mhchem's text mode or its
// oxidation-state and electron-dot forms. \pu{75.3 J // mol K} is a
// number with its units: the units upright, // as a fraction, a space
// as a thin space and an exponent as a superscript.
//
// Both throw on what they cannot read; tex.js turns that into a formula
// it cannot draw, so the source is shown as written.

const MAX = 2000;

// Arrows, longest first so <=>> is not read as <=> and >.
const ARROWS = [
  ['<=>>', '\\xrightleftharpoons'],
  ['<<=>', '\\xrightleftharpoons'],
  ['<-->', '\\xrightleftarrows'],
  ['<=>', '\\xrightleftharpoons'],
  ['<->', '\\xleftrightarrow'],
  ['->', '\\xrightarrow'],
  ['<-', '\\xleftarrow'],
];

// The end of the braced group or $...$ that starts at i, or -1.
function closeOf(s, i) {
  if (s[i] === '$') return s.indexOf('$', i + 1);
  let depth = 0;
  for (let j = i; j < s.length; j++) {
    if (s[j] === '\\') {
      j++;
      continue;
    }
    if (s[j] === '{') depth++;
    else if (s[j] === '}' && --depth === 0) return j;
  }
  return -1;
}

// The text of a [bracket] at i, and the index after it, or null.
function bracket(s, i) {
  if (s[i] !== '[') return null;
  let depth = 0;
  for (let j = i + 1; j < s.length; j++) {
    if (s[j] === '\\') {
      j++;
      continue;
    }
    if (s[j] === '{') depth++;
    else if (s[j] === '}') depth--;
    else if (s[j] === ']' && depth === 0) return { text: s.slice(i + 1, j), end: j + 1 };
  }
  throw new Error('an unclosed [ in \\ce');
}

const isUpper = (c) => c >= 'A' && c <= 'Z';
const isLower = (c) => c >= 'a' && c <= 'z';
const isDigit = (c) => c >= '0' && c <= '9';
// Any white space: a reply may carry \r\n or a no-break space.
const isSpace = (c) => /\s/.test(c);

// The text of a script after ^ or _ at i: {...}, or a run such as 2+ or
// II, and the index after it.
function script(s, i, charge) {
  if (s[i] === '{') {
    const close = closeOf(s, i);
    if (close < 0) throw new Error('an unclosed { in \\ce');
    return { text: s.slice(i + 1, close), end: close + 1 };
  }
  if (s[i] === '$') {
    const close = closeOf(s, i);
    if (close < 0) throw new Error('an unclosed $ in \\ce');
    return { text: s.slice(i + 1, close), end: close + 1, math: true };
  }
  const run = charge ? /[0-9]*[+-]|[0-9]+|[A-Za-z]+/y : /[0-9]+|[A-Za-z]/y;
  run.lastIndex = i;
  const m = run.exec(s);
  if (!m) throw new Error('a script without its text in \\ce');
  return { text: m[0], end: i + m[0].length };
}

// sup writes a superscript: a charge, an oxidation state, a mass number.
function sup(text, math) {
  if (math) return `^{${text}}`;
  const m = /^([0-9]*)([+-])$/.exec(text);
  if (m) return `^{${m[1]}${m[2] === '-' ? '-' : '+'}}`;
  if (/^[A-Za-z]+$/.test(text)) return `^{\\mathrm{${text}}}`;
  return `^{${text}}`;
}

export function ceToTex(src) {
  if (typeof src !== 'string' || src.length > MAX) throw new Error('\\ce too long');
  const s = src;
  let out = '';
  let i = 0;
  // start: at the start of a word, where digits are a coefficient and a
  // script is an isotope's. formula: after an element or a bracket,
  // where digits are a subscript.
  let start = true;
  let formula = false;
  let prescript = false;
  // A control word at the end of out and a letter after it stay apart.
  // Only the letters at the end are looked at: out grows with every part.
  const endsInWord = () => {
    let k = out.length;
    while (k > 0 && /[A-Za-z]/.test(out[k - 1])) k--;
    return k < out.length && k > 0 && out[k - 1] === '\\';
  };
  const emit = (tex) => {
    out += /^[A-Za-z]/.test(tex) && endsInWord() ? ` ${tex}` : tex;
  };
  while (i < s.length) {
    const c = s[i];
    if (isSpace(c)) {
      while (i < s.length && isSpace(s[i])) i++;
      if (!out.endsWith(' ')) out += ' ';
      start = true;
      formula = false;
      continue;
    }
    // A word on its own: + between species, v and ^ for a precipitate and
    // a gas.
    const word = /[^\s]+/y;
    word.lastIndex = i;
    const w = start ? word.exec(s)[0] : '';
    if (start && (w === '+' || w === 'v' || w === '^' || w === '=' || w === '-')) {
      emit({ '+': '+', v: '\\downarrow', '^': '\\uparrow', '=': '=', '-': '-' }[w]);
      i += w.length;
      continue;
    }
    const arrow = ARROWS.find(([a]) => s.startsWith(a, i));
    if (arrow) {
      i += arrow[0].length;
      const above = bracket(s, i);
      if (above) i = above.end;
      const below = above ? bracket(s, i) : null;
      if (below) i = below.end;
      const label = (b) => (b && b.text.trim() ? ceLabel(b.text) : '');
      const under = label(below);
      emit(`${arrow[1]}${under ? `[${under}]` : ''}{${label(above)}}`);
      start = true;
      formula = false;
      continue;
    }
    if (c === '$') {
      const close = closeOf(s, i);
      if (close < 0) throw new Error('an unclosed $ in \\ce');
      emit(`{${s.slice(i + 1, close)}}`);
      i = close + 1;
      start = false;
      formula = true;
      continue;
    }
    if (c === '\\') {
      const m = /\\([A-Za-z]+|.)/y;
      m.lastIndex = i;
      const got = m.exec(s);
      if (!got) throw new Error('a backslash at the end of \\ce');
      emit(got[0]);
      i += got[0].length;
      start = false;
      formula = true;
      continue;
    }
    if (c === '{') {
      const close = closeOf(s, i);
      if (close < 0) throw new Error('an unclosed { in \\ce');
      emit(`{${s.slice(i + 1, close)}}`);
      i = close + 1;
      start = false;
      formula = true;
      continue;
    }
    if (c === '^' || c === '_') {
      const sc = script(s, i + 1, c === '^');
      const tex = c === '^' ? sup(sc.text, sc.math) : `_{${sc.text}}`;
      // An isotope's numbers come before its symbol, on an empty base:
      // ^{227}_{90}Th.
      emit((start || !formula) && !prescript ? `{}${tex}` : tex);
      i = sc.end;
      prescript = (start || prescript) && i < s.length && (s[i] === '^' || s[i] === '_');
      start = false;
      formula = !prescript;
      continue;
    }
    if (isDigit(c)) {
      const m = /[0-9]+(?:[.,][0-9]+)?(?:\/[0-9]+)?/y;
      m.lastIndex = i;
      const num = m.exec(s)[0];
      if (start || !formula) {
        // A coefficient: 2H2O, 1/2O2.
        const frac = /^([0-9]+)\/([0-9]+)$/.exec(num);
        emit(frac ? `\\tfrac{${frac[1]}}{${frac[2]}}` : num);
        i += num.length;
        start = false;
        formula = false;
        continue;
      }
      // After a formula, digits are a subscript, as in mhchem: NO3- is
      // nitrate, and Ca2+ is Ca with 2 below and + above. A charge of
      // more than one is written Ca^2+.
      const digits = /^[0-9]+/.exec(num)[0];
      emit(`_{${digits}}`);
      i += digits.length;
      continue;
    }
    if (isUpper(c) || isLower(c)) {
      const m = /[A-Za-z]+/y;
      m.lastIndex = i;
      let letters = m.exec(s)[0];
      // An element is a capital and up to two small letters; a run of
      // capitals is several elements: NaCl, CO, HCl.
      if (isUpper(c)) letters = /^[A-Z][a-z]*/.exec(letters)[0];
      emit(`\\mathrm{${letters}}`);
      i += letters.length;
      start = false;
      formula = true;
      continue;
    }
    if (c === '(' || c === '[') {
      emit(c === '[' ? '\\lbrack ' : '(');
      i++;
      start = false;
      formula = false;
      continue;
    }
    if (c === ')' || c === ']') {
      emit(c === ']' ? '\\rbrack ' : ')');
      i++;
      start = false;
      formula = true;
      continue;
    }
    if (c === '+' || c === '-') {
      // At the end of a formula, a charge: Na+, OH-, H+(aq), Na+, Cl-.
      // Between two parts of one, a bond: CH3-CH3, CH3-(CH2)4-CH3.
      const next = s[i + 1];
      const ends = next === undefined || isSpace(next) || next === ')' || next === ']' || next === '$'
        || next === ',' || next === ';' || /^\((?:aq|s|l|g|sln|cr)\)/.test(s.slice(i + 1, i + 6));
      if (formula && ends) emit(sup(c));
      else if (c === '-' && formula) emit('\\mathord{-}');
      else emit(c);
      i++;
      start = false;
      continue;
    }
    if (c === '=' || c === '#') {
      emit(c === '=' ? '\\mathord{=}' : '\\mathord{\\equiv}');
      i++;
      start = false;
      formula = false;
      continue;
    }
    if (c === '*' || c === '.' || c === '·') {
      // An adduct: CuSO4*5H2O. What follows starts a new formula.
      emit('\\,\\cdot\\,');
      i++;
      start = true;
      formula = false;
      continue;
    }
    if (c === '&' || c === ',' || c === ';' || c === ':' || c === '~' || c === '<' || c === '>' || c === '|' || c === '/' || c === '!' || c === '?' || c === "'") {
      emit(c === '~' ? '\\sim ' : c);
      i++;
      start = c === '&';
      formula = false;
      continue;
    }
    throw new Error(`a character \\ce cannot read: ${c}`);
  }
  return out.trim();
}

// ceLabel reads what goes over or under an arrow: maths ($...$), text
// ({text above}, as mhchem writes it), or words. A word of small letters
// is text, with a space each side: cat. \Delta, UV light, conc. H2SO4.
// What lies between two such words is one formula, read as \ce reads it,
// spaces and all: \Delta G < 0, \frac 1 2. A word runs to a space
// outside braces and $...$: \pu{200 °C} and $T > 0$ are one word each.
function ceLabel(text) {
  const t = text.trim();
  if (/^\$[^$]*\$$/.test(t)) return t.slice(1, -1);
  if (/^\{[^{}]*\}$/.test(t)) return `\\text{${t.slice(1, -1)}}`;
  const parts = [];
  let run = [];
  const flush = () => {
    if (run.length) parts.push(ceToTex(run.join(' ')));
    run = [];
  };
  for (const w of labelWords(t)) {
    if (/^[a-z]{2,}\.?$/.test(w)) {
      flush();
      parts.push(`\\text{${w}}`);
    } else {
      run.push(w);
    }
  }
  flush();
  return parts.join('\\ ');
}

function labelWords(t) {
  const words = [];
  let word = '';
  let depth = 0;
  let maths = false;
  for (let i = 0; i < t.length; i++) {
    const c = t[i];
    if (c === '\\') {
      word += t.slice(i, i + 2);
      i++;
      continue;
    }
    if (c === '$') maths = !maths;
    else if (!maths && c === '{') depth++;
    else if (!maths && c === '}' && depth > 0) depth--;
    if (isSpace(c) && depth === 0 && !maths) {
      if (word) words.push(word);
      word = '';
    } else {
      word += c;
    }
  }
  if (word) words.push(word);
  return words;
}

// puToTex reads a physical unit: a number, then units, with // or / for
// division and ^ or a digit after a unit for its power.
export function puToTex(src) {
  if (typeof src !== 'string' || src.length > MAX) throw new Error('\\pu too long');
  // A number: 1.2e-3, 1.2e{-3}, 1.2 \times 10^-3, 10^{-3}, and \pm
  // another.
  const exp = '(?:([-+]?[0-9]+)|\\{\\s*([-+]?[0-9]+)\\s*\\})';
  // The spaces round it are trimmed first: a lazy (.*?) before \s*$ is
  // tried at every space of a long run, a time each.
  const m = /^([-+]?[0-9.,]+(?:\s*(?:e|E|\\times\s*10\^?|\^)\s*(?:[-+]?[0-9]+|\{\s*[-+]?[0-9]+\s*\})|\s*\\pm\s*[0-9.,]+)*)?\s*(.*)$/s.exec(src.trim());
  let num = m[1] || '';
  // A mantissa starts where its run of digits does, so a long run is not
  // tried again from each of its digits.
  num = num.replace(new RegExp(`(?<![0-9.,])([0-9.,]+)\\s*[eE]\\s*${exp}`, 'g'), (_, n, a, b) => `${n}\\times 10^{${a || b}}`)
    .replace(new RegExp(`\\\\times\\s*10\\^?\\s*${exp}`, 'g'), (_, a, b) => `\\times 10^{${a || b}}`)
    .replace(new RegExp(`([0-9])\\s*\\^\\s*${exp}`, 'g'), (_, d, a, b) => `${d}^{${a || b}}`);
  const units = m[2];
  if (!units) return num;
  const half = (part) => {
    // A dot between units is a product, as a space is: J.mol is J mol.
    // No lookbehind: Safari before 16.4 cannot parse one, and a module
    // it cannot parse stops every module that imports it.
    const words = part.replace(/([A-Za-z0-9}])\.(?=[A-Za-z\\])/g, '$1 ').split(/[\s*]+/).filter(Boolean);
    // A prefix written as a command goes with the unit after it: \mu m.
    for (let k = words.length - 2; k >= 0; k--) {
      if (/^\\[A-Za-z]+$/.test(words[k])) words.splice(k, 2, `${words[k]} ${words[k + 1]}`);
    }
    return words.map(unit).join('\\,');
  };
  let tex;
  const slashes = units.split('//');
  if (slashes.length === 2) tex = `\\frac{${half(slashes[0])}}{${half(slashes[1])}}`;
  else if (slashes.length === 1) {
    const parts = units.split('/');
    tex = parts.map(half).join('/');
  } else throw new Error('\\pu with more than one //');
  return num ? `${num}\\,${tex}` : tex;
}

// unit draws one unit with its power: m, s^-1, m2, \mu m, °C.
function unit(u) {
  const m = /^(\\[A-Za-z]+\s*)?([A-Za-z°Ωµμ%]+)?(?:\^?\{?([-+]?[0-9]+)\}?)?$/.exec(u);
  if (!m || (!m[1] && !m[2])) throw new Error(`a unit \\pu cannot read: ${u}`);
  const prefix = m[1] ? m[1].trim() : '';
  const name = m[2] ? `\\mathrm{${m[2]}}` : '';
  const power = m[3] ? `^{${m[3]}}` : '';
  return `${prefix}${prefix && name ? ' ' : ''}${name}${power}`;
}
