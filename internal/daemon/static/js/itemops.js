// The changes the page makes to a value that holds several items: the
// panel widths, the panels each conversation shows, the folded groups.
//
// In the desktop window each change is sent to the daemon as it is here,
// and the daemon makes it to the value as the file has it then (see
// internal/daemon/windowstate_ops.go), so an item another window changed
// since this page started is kept. The page makes the same change to its
// own copy at once, which is what it draws until the answer comes. Both
// are held to the cases in internal/daemon/testdata/window_state_ops.json.
//
// A value is a string or null (nothing kept). One that is not of the
// shape a change expects reads as empty, as the page has always read it.

// applyItemOps is value with ops made to it, in order.
export function applyItemOps(value, ops) {
  let v = value === undefined ? null : value;
  for (const op of ops) v = applyOne(v, op);
  return v;
}

function parse(v) {
  if (v === null) return undefined;
  try {
    return JSON.parse(v);
  } catch {
    return undefined;
  }
}

// An object of fields.
function objectOf(v) {
  const o = parse(v);
  return o !== null && typeof o === 'object' && !Array.isArray(o) ? o : {};
}

// A list of names: the strings, each once, in the order they first come.
function namesOf(v) {
  const a = parse(v);
  return Array.isArray(a) ? [...new Set(a.filter((s) => typeof s === 'string'))] : [];
}

// A list of [id, [names]], the one changed longest ago first.
function entriesOf(v) {
  const a = parse(v);
  if (!Array.isArray(a)) return [];
  return a
    .filter((e) => Array.isArray(e) && typeof e[0] === 'string' && Array.isArray(e[1]))
    .map((e) => [e[0], e[1].filter((n) => typeof n === 'string')]);
}

function applyOne(v, op) {
  switch (op.op) {
    case 'set':
      return op.value;
    case 'init':
      // What a page held before the file existed: it does not replace a
      // value another window has written since.
      return v !== null ? v : op.value;
    case 'merge':
      return JSON.stringify({ ...objectOf(v), ...op.fields });
    case 'add': {
      const list = namesOf(v);
      for (const s of op.items) if (!list.includes(s)) list.push(s);
      return JSON.stringify(list);
    }
    case 'remove':
      return JSON.stringify(namesOf(v).filter((s) => !op.items.includes(s)));
    case 'rename': {
      let list = namesOf(v);
      if (op.from !== op.to && list.includes(op.from)) {
        list = list.filter((s) => s !== op.from);
        if (!list.includes(op.to)) list.push(op.to);
      }
      return JSON.stringify(list);
    }
    case 'entry': {
      // The entry for op.id becomes the newest. One there already has the
      // names in op.change put in (true) or taken out (false), and keeps
      // the rest; one that is not there is made with op.else.
      const list = entriesOf(v);
      const found = list.find((e) => e[0] === op.id);
      let names;
      if (!found) {
        names = [...(op.else || [])];
      } else {
        names = [...found[1]];
        for (const [name, on] of Object.entries(op.change || {})) {
          if (!on) names = names.filter((n) => n !== name);
          else if (!names.includes(name)) names.push(name);
        }
      }
      return JSON.stringify([...list.filter((e) => e[0] !== op.id), [op.id, names]].slice(-op.keep));
    }
    case 'drop':
      return JSON.stringify(entriesOf(v).filter((e) => e[0] !== op.id));
    default:
      return v;
  }
}
