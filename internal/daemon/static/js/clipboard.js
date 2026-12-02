// The system clipboard, for the terminal panels' copy and paste.
//
// In the desktop window it is the window's own: internal/gui binds
// lcClipboardRead and lcClipboardWrite, which answer only a call carrying
// the token the window puts into its own pages (lcClipboardToken). Going
// through the engine's editing commands did not reach a terminal's text in
// the macOS window. In a browser it is the browser's (navigator.clipboard),
// which may ask the person once before a page reads it.

// native is whether the desktop window's clipboard is there.
export function nativeClipboard() {
  return typeof window !== 'undefined'
    && typeof window.lcClipboardRead === 'function'
    && typeof window.lcClipboardWrite === 'function'
    && typeof window.lcClipboardToken === 'string' && window.lcClipboardToken !== '';
}

export async function clipboardWrite(text) {
  if (nativeClipboard()) return window.lcClipboardWrite(window.lcClipboardToken, text);
  if (typeof navigator !== 'undefined' && navigator.clipboard && navigator.clipboard.writeText) {
    return navigator.clipboard.writeText(text);
  }
  throw new Error('there is no clipboard to write to here');
}

export async function clipboardRead() {
  if (nativeClipboard()) return window.lcClipboardRead(window.lcClipboardToken);
  if (typeof navigator !== 'undefined' && navigator.clipboard && navigator.clipboard.readText) {
    return navigator.clipboard.readText();
  }
  throw new Error('there is no clipboard to read here');
}

// copiedText is a terminal's selected text as it is copied: each row's
// trailing blanks dropped, as a terminal drops the cells nothing was
// written to, and no trailing empty rows.
export function copiedText(text) {
  const rows = String(text || '').replace(/\r\n?/g, '\n').split('\n').map((r) => r.replace(/[  ]+$/, ''));
  while (rows.length > 1 && rows[rows.length - 1] === '') rows.pop();
  return rows.join('\n');
}
