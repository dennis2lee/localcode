// The splash's script, inlined into the page by splash.go: the page is a
// data: URL, and there is no server yet to fetch a script from.
// test/webui/splash.test.js runs it against the elements it reads.
(() => {
  // The failure page takes no step and no version. Both are sent from Go
  // over the webview's Eval channel, and one sent just before a failure
  // can run in the page that shows it, which would put a step's text over
  // the reason and drop its link.
  const failed = () => document.body.classList.contains('failed');

  // Called from Go as each step begins, and again every half second until
  // the start is over (splashState in splashstate.go). Guarded because the first
  // message can race the document: Eval on a page that has not finished
  // parsing would otherwise throw into a console nobody is reading.
  window.lcStatus = (text) => {
    if (failed()) return;
    const el = document.getElementById('status');
    if (el) el.textContent = text;
  };
  // The version label starts empty and is filled only here. It used to
  // start as this shell's own, which after an update is the copy the
  // shortcut points at rather than the one about to run: the window said
  // v0.108.1 while its status line said "starting localcode 0.109.0".
  // Written as soon as the binary that is starting has been read, and
  // not before, because until then nothing here knows what will serve.
  window.lcVersion = (text) => {
    if (failed()) return;
    const el = document.getElementById('version');
    if (el) el.textContent = text;
  };

  // Where the window has no frame of its own, it bound lcWindowCommand
  // before this page loaded, and this page draws the frame's buttons:
  // the same test, and the same commands, as the Web UI's own title bar.
  if (typeof window.lcWindowCommand === 'function') {
    const bar = document.getElementById('bar');
    const drag = bar.querySelector('.drag');
    bar.hidden = false;
    drag.addEventListener('pointerdown', (e) => {
      if (e.button !== 0) return;
      e.preventDefault();
      window.lcWindowCommand('drag');
    });
    drag.addEventListener('dblclick', () => window.lcWindowCommand('maximize'));
    for (const b of bar.querySelectorAll('button')) {
      b.addEventListener('click', () => window.lcWindowCommand(b.dataset.cmd));
    }
    const close = document.getElementById('close');
    close.hidden = false;
    close.addEventListener('click', () => window.lcWindowCommand('close'));
  }

  // What a failure's help offers, drawn by Go only where it applies:
  // opening the folder the config file is in, and starting again in this
  // window once the file is fixed. Shown only where the window bound
  // what they call.
  const open = document.getElementById('open');
  if (open && typeof window.lcOpenFolder === 'function') {
    open.hidden = false;
    open.addEventListener('click', () => window.lcOpenFolder());
  }
  const again = document.getElementById('again');
  if (again && typeof window.lcStartAgain === 'function') {
    again.hidden = false;
    again.addEventListener('click', () => window.lcStartAgain());
  }

  // A link on a failure opens in the system's browser. WebView2 hands a
  // target="_blank" request to the window, which passes it on; WKWebView
  // asks nobody and the click does nothing, so where the window binds
  // lcOpenExternal the click goes there, as js/links.js does in the Web UI.
  const openLink = (e) => {
    const a = e.target && e.target.closest ? e.target.closest('a[href]') : null;
    if (!a || typeof window.lcOpenExternal !== 'function') return;
    if (e.button !== 0 && e.button !== 1) return;
    e.preventDefault();
    window.lcOpenExternal(a.href);
  };
  document.addEventListener('click', openLink);
  document.addEventListener('auxclick', openLink);
})();
