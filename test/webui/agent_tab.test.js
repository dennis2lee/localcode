'use strict';

// Tab cycles the agent from the prompt box and from nowhere else.
//
// It used to work with focus anywhere outside a text field, and the browser
// panel's picture is an <img>, not a field. Every Tab typed into a page in
// the panel went to the page and also switched the agent: four of them,
// moving between a router's login fields, took a conversation from an
// agent with the browser tool to a read-only one.

const test = require('node:test');
const assert = require('node:assert/strict');

const { load } = require('./harness');

const agentSwitches = (app) => app.callsTo('POST', /\/agent$/).map((c) => c.body.agent);

test('Tab in the prompt box switches to the next agent, Shift+Tab to the previous', async () => {
  const app = await load();

  // The document-level listener, which is the one that switches, with the
  // prompt box as the target the key went to.
  const tab = app.document.fire('keydown', { key: 'Tab', target: app.el('input') });
  await app.settle();
  assert.equal(tab.defaultPrevented, true, 'the key also moved the focus');
  assert.deepEqual(agentSwitches(app), ['plan']);

  app.press('Tab', { shiftKey: true });
  await app.settle();
  assert.deepEqual(agentSwitches(app), ['plan', 'plan'],
    'Shift+Tab from general-purpose, the first of two, wraps to the last');
});

test('Tab with the focus anywhere but the prompt box leaves the agent alone', async () => {
  const app = await load({ globals: { lcGUI: true } });
  const targets = {
    'nothing focused': app.document.body,
    'the browser panel': app.el('browser-view'),
    'a button': app.el('settings-btn'),
    'the address bar': app.el('browser-url'),
  };
  for (const [where, target] of Object.entries(targets)) {
    for (const shiftKey of [false, true]) {
      const ev = app.document.fire('keydown', { key: 'Tab', shiftKey, target });
      await app.settle();
      assert.equal(ev.defaultPrevented, false, `${where}: the key did not keep its own job`);
    }
  }
  assert.deepEqual(agentSwitches(app), [], 'Tab outside the prompt box switched the agent');
});
