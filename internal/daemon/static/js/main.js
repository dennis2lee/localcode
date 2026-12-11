import {
  inputEl, sendBtn, agentSelectEl, newSessionBtn, newGroupBtn, deleteAllSessionsBtn, sessionFilterEl, mcpResetBtn,
  permissionAllowBtn, permissionAllowSessionBtn, permissionAllowAlwaysBtn, permissionDenyBtn,
  permissionAllowDirBtn, permissionAllowOutsideBtn,
  autoDelegateBtn, delegateCloseBtn, delegateEnabledCheckbox, delegateAgentSelect,
  delegateMatchAddBtn, delegateMatchInput,
  permissionStatusBtn, permissionSettingsCloseBtn, skipPermissionsCheckbox, ruleAddBtn,
  scheduleBtn, scheduleCancelBtn, scheduleSaveBtn, scheduleWhenInput, schedulePromptInput,
  scheduleDetailsCloseBtn,
  debateBtn, debateCancelBtn, debateStartBtn, debateRoundsInput, debateTaskInput,
  workspaceBtn, workspaceCancelBtn, workspaceSaveBtn, workspaceInput, stopBtn, detachBtn,
  workspaceBrowseBtn, workspaceRevealBtn, workspaceStopBusyBtn, taskCancelBtn, taskDeleteBtn, taskCloseBtn, tasksDeleteAllBtn,
  windowBarEl, windowMinimizeBtn, windowMaximizeBtn, windowCloseBtn, windowEdgesEl, windowTitleEl, windowEdges,
  effortBtn,
} from './dom.js';
import { app, session } from './state.js';
import { uploadFile, switchAgent } from './api.js';
import { appendError, jumpToTurn } from './transcript.js';
import { openFind, closeFind, findIsOpen, wireFind } from './find.js';
import { renderTasks, renderStatusBar } from './render.js';
import {
  sendMessage, cancelTurn, detachChild, autoResizeInput, insertAtCursor,
  atInputStart, atInputEnd, historyPrev, historyNext,
  navigatingHistory, endHistoryNavigation, addImageFile,
} from './composer.js';
import { loadAgents, loadCommands, loadSkills, loadSlashCommands, loadSettings, loadWorkspace, loadMCPServers, loadVersion, cycleAgent, resetMCPServers } from './loaders.js';
import { loadSessions, selectSession, createNewSession, deleteAllSessions, wireArchiveDrop, wireSessionDragGuard, loadArchived, rememberedOpenSession, renderSessionList, promptCreateGroup } from './sessions.js';
import { wireZoom, applyZoom } from './zoom.js';
import { readPref } from './prefs.js';
import {
  openScheduleDialog, closeScheduleDialog, saveSchedule, previewWhen,
  closeScheduleDetails,
} from './schedules.js';
import {
  openDebateDialog, closeDebateDialog, startDebate, renderDebatePreview,
} from './debate.js';
import {
  resolvePermission, openAutoDelegateSettings, closeDelegateModal, saveAutoDelegate, addDelegateMatch,
  openEffort,
  openPermissionSettings, closePermissionSettings, addPermissionRule,
  wireSessionPermissionCheckboxes,
  openWorkspacePicker, closeWorkspaceModal, saveWorkspace, anyModalOpen, permissionRequest,
  browseWorkspace, revealWorkspace, stopBlockingTurns,
} from './modals.js';
import { closeTaskView, cancelOpenTask, deleteOpenTask, deleteAllTasks, taskView } from './taskview.js';
import { wirePromptDialog, askText, askConfirm, anyPromptOpen } from './prompt.js';
import { initResizers } from './resize.js';
import { tryComplete, resetCompletion } from './complete.js';
import { initSettings, settings, refreshSettingsIfOpen } from './settings.js';
import { initBrowserPanel, renderBrowserPanel } from './browser.js';
import { initSSHPanel, renderSSHPanel } from './ssh.js';
import { initPowerShellPanel, renderPowerShellPanel } from './powershell.js';
import { initRDPPanel, renderRDPPanel } from './rdp.js';
import { initAppsPanel, renderAppsPanel, appsPicker } from './apps.js';
import { initAway } from './away.js';
import { initTranslate, translateOpen, closeTranslate } from './translate.js';
import { wireExternalLinks } from './links.js';

agentSelectEl.addEventListener('change', async () => {
  const name = agentSelectEl.value;
  if (!session.sessionID || name === session.currentAgent) return;
  try {
    await switchAgent(session.sessionID, name);
    // currentAgent updates from the agent.switched event this call causes
    // the daemon to broadcast — see events.js — not here, so every client
    // (including this one) reacts the same way.
  } catch (err) {
    agentSelectEl.value = session.currentAgent; // revert the dropdown on failure
    appendError(`failed to switch agent: ${err}`);
  }
});

wireFind();
newSessionBtn.addEventListener('click', createNewSession);
newGroupBtn.addEventListener('click', promptCreateGroup);
deleteAllSessionsBtn.addEventListener('click', deleteAllSessions);
// The panel filter is client-side only: typing narrows the rows already
// held in app.sessions, and clearing it shows them all again. No fetch,
// so no new failure mode — the worst a keystroke can do is show fewer rows.
sessionFilterEl.addEventListener('input', () => {
  app.sessionFilter = sessionFilterEl.value;
  renderSessionList();
});
mcpResetBtn.addEventListener('click', resetMCPServers);

inputEl.addEventListener('dragover', (e) => {
  e.preventDefault();
  inputEl.classList.add('drag-over');
});
inputEl.addEventListener('dragleave', () => inputEl.classList.remove('drag-over'));
inputEl.addEventListener('drop', async (e) => {
  e.preventDefault();
  inputEl.classList.remove('drag-over');
  const files = e.dataTransfer && e.dataTransfer.files;
  if (!files || files.length === 0 || !session.sessionID) return;
  for (const file of files) {
    // An image goes on the composer as an image, the same way a pasted one
    // does, so the model receives it as an image block. Anything else is
    // uploaded and named by path, as before: the model reads it as text.
    if (((file.type || '') + '').toLowerCase().startsWith('image/')) {
      await addImageFile(file);
      continue;
    }
    try {
      const path = await uploadFile(session.sessionID, file);
      insertAtCursor(inputEl, `[attached file: ${path}]\n`);
    } catch (err) {
      appendError(`upload failed (${file.name}): ${err}`);
    }
  }
  autoResizeInput();
});

stopBtn.addEventListener('click', cancelTurn);
detachBtn.addEventListener('click', detachChild);

// submitPrompt is the one way a prompt leaves the box, whichever control
// asked for it. Enter and the Send button have to stay the same thing:
// a split between them is the kind nobody finds by reading.
function submitPrompt() {
  return sendMessage();
}

sendBtn.addEventListener('click', submitPrompt);
inputEl.addEventListener('input', () => {
  autoResizeInput();
  // Typing ends a history walk: what is in the box is now this person's
  // own text, and the next Up should start again from the newest entry
  // instead of continuing the walk over the top of an edit. Only real
  // typing fires this — setting .value from code (which is how recall
  // fills the box) does not.
  endHistoryNavigation();
  // The hint under the box is about what is in the box, so it moves
  // with it.
  renderStatusBar();
});
inputEl.addEventListener('keydown', (e) => {
  if (e.key === 'Enter' && !e.shiftKey) {
    e.preventDefault();
    submitPrompt();
  } else if (e.key === 'Escape') {
    e.preventDefault();
    // An open translation goes first: Escape puts it away, and a second
    // Escape stops the turn.
    if (translateOpen()) closeTranslate();
    else cancelTurn();
  } else if (e.key === 'ArrowUp' && !e.altKey && (atInputStart() || navigatingHistory())) {
    // Either the caret is at the very top, which starts a walk, or one is
    // already under way — in which case recall has parked the caret at the
    // end of the text it inserted and the key means "keep going".
    //
    // Not with Alt held: that is the transcript jump below, and this
    // listener is on the input and therefore runs first. Without the
    // guard, Alt+Up with the caret at the top would recall a prompt
    // instead of moving the view, which is a different thing entirely.
    if (historyPrev()) e.preventDefault();
  } else if (e.key === 'ArrowDown' && !e.altKey && (atInputEnd() || navigatingHistory())) {
    if (historyNext()) e.preventDefault();
  } else if (e.key === 'ArrowRight') {
    // Completion, but only at the very end of a one-word "/name".
    // Anywhere else the key moves the caret, which is what it is for.
    if (tryComplete()) {
      e.preventDefault();
      renderStatusBar();
    }
  }
});

// Esc works even when focus is not in the prompt box, matching the TUI.
//
// Tab does not. It cycles the agent from the prompt box and nowhere else.
// Focus anywhere else belongs to what holds it: the browser panel sends
// the key on to its page, where it moves between a login form's fields,
// and the agent used to change on every one of those presses as well.
// Four of them took a conversation from an agent with the browser tool to
// one without it, in the middle of a login. Under a modal the prompt box
// cannot be where the key lands, and the check says so anyway.
document.addEventListener('keydown', (e) => {
  // Ctrl+F, or Cmd+F, over the browser's own find.
  //
  // Taken rather than left alone, and in the browser as well as the
  // desktop window. The window has no find at all without this; the
  // browser has one that searches a page, and what is on the page is a
  // conversation whose newest end is the interesting one. See find.js.
  if ((e.key === 'f' || e.key === 'F') && (e.ctrlKey || e.metaKey)
    && !e.altKey && !e.shiftKey && !anyModalOpen()) {
    e.preventDefault();
    openFind();
    return;
  }
  // An open find bar owns Escape, on the same terms as a window: putting
  // the bar away is what Escape means while it is up. Except in the
  // prompt box, whose own Escape is older than this and means the box.
  if (e.key === 'Escape' && findIsOpen() && e.target !== inputEl) {
    e.preventDefault();
    closeFind();
    return;
  }
  // A translation balloon likewise, from anywhere but the prompt box,
  // whose own listener has already put it away.
  if (e.key === 'Escape' && translateOpen() && e.target !== inputEl) {
    e.preventDefault();
    closeTranslate();
    return;
  }
  // An open window owns Escape. The permission request has always said
  // so; the settings window says it now for the same reason, and it is
  // the stronger case: somebody who opened settings mid-turn, changed
  // nothing, and pressed Escape to put the window away has not asked to
  // throw the turn away with it. A question dialog says it too: Escape
  // answers "no", and answering a question is not stopping the work.
  if (e.key === 'Escape' && e.target !== inputEl && !permissionRequest.isOpen && !settings.isOpen && !anyPromptOpen() && !appsPicker.isOpen) {
    cancelTurn();
    return;
  }
  // Alt+Up / Alt+Down walk your own turns. It works with focus in the
  // prompt box, which is where focus almost always is — the input's own
  // listener skips Arrow keys with Alt held so this one gets them.
  //
  // Alt rather than a bare key because both arrows already mean
  // something in the box (prompt recall) and something in a browser
  // (scrolling); and not Ctrl or Cmd, which are the browser's own
  // word-and-document jumps.
  if ((e.key === 'ArrowUp' || e.key === 'ArrowDown') && e.altKey
    && !e.ctrlKey && !e.metaKey && !anyModalOpen()) {
    if (jumpToTurn(e.key === 'ArrowUp' ? -1 : 1)) e.preventDefault();
    return;
  }
  if (e.key === 'Tab' && e.target === inputEl && !e.ctrlKey && !e.metaKey && !e.altKey && !anyModalOpen()) {
    e.preventDefault();
    cycleAgent(e.shiftKey ? -1 : 1);
  }
});

permissionAllowBtn.addEventListener('click', () => resolvePermission(true, 'once'));
permissionAllowSessionBtn.addEventListener('click', () => resolvePermission(true, 'session'));
permissionAllowAlwaysBtn.addEventListener('click', () => resolvePermission(true, 'always'));
permissionDenyBtn.addEventListener('click', () => resolvePermission(false, 'once'));
// The two answers a workspace-boundary question takes.
permissionAllowDirBtn.addEventListener('click', () => resolvePermission(true, 'outside-dir'));
permissionAllowOutsideBtn.addEventListener('click', () => resolvePermission(true, 'outside-all'));

autoDelegateBtn.addEventListener('click', openAutoDelegateSettings);
delegateCloseBtn.addEventListener('click', closeDelegateModal);
delegateEnabledCheckbox.addEventListener('change', () => {
  saveAutoDelegate({ enabled: delegateEnabledCheckbox.checked });
});
delegateAgentSelect.addEventListener('change', () => {
  saveAutoDelegate({ agent: delegateAgentSelect.value });
});
delegateMatchAddBtn.addEventListener('click', addDelegateMatch);
delegateMatchInput.addEventListener('keydown', (e) => {
  if (e.key === 'Enter') { e.preventDefault(); addDelegateMatch(); }
});
scheduleBtn.addEventListener('click', openScheduleDialog);
scheduleCancelBtn.addEventListener('click', closeScheduleDialog);
scheduleSaveBtn.addEventListener('click', saveSchedule);
scheduleDetailsCloseBtn.addEventListener('click', closeScheduleDetails);
scheduleWhenInput.addEventListener('input', previewWhen);
// Enter in the When field moves on rather than submitting: the request
// is still empty at that point, and submitting would only produce the
// error saying so.
scheduleWhenInput.addEventListener('keydown', (e) => {
  if (e.key === 'Enter') { e.preventDefault(); schedulePromptInput.focus(); }
});
debateBtn.addEventListener('click', openDebateDialog);
debateCancelBtn.addEventListener('click', closeDebateDialog);
debateStartBtn.addEventListener('click', startDebate);
debateRoundsInput.addEventListener('input', renderDebatePreview);
debateTaskInput.addEventListener('input', renderDebatePreview);
permissionStatusBtn.addEventListener('click', openPermissionSettings);
effortBtn.addEventListener('click', openEffort);
permissionSettingsCloseBtn.addEventListener('click', closePermissionSettings);
// The four switches are per conversation, wired in one place because
// they behave identically. The daemon-wide default is config.json's.
wireSessionPermissionCheckboxes();
ruleAddBtn.addEventListener('click', addPermissionRule);

workspaceBtn.addEventListener('click', openWorkspacePicker);
workspaceBrowseBtn.addEventListener('click', browseWorkspace);
workspaceRevealBtn.addEventListener('click', revealWorkspace);
workspaceStopBusyBtn.addEventListener('click', stopBlockingTurns);
taskCloseBtn.addEventListener('click', closeTaskView);
taskCancelBtn.addEventListener('click', cancelOpenTask);
taskDeleteBtn.addEventListener('click', deleteOpenTask);
tasksDeleteAllBtn.addEventListener('click', deleteAllTasks);
workspaceCancelBtn.addEventListener('click', closeWorkspaceModal);
workspaceSaveBtn.addEventListener('click', saveWorkspace);
workspaceInput.addEventListener('keydown', (e) => {
  if (e.key === 'Enter') { e.preventDefault(); saveWorkspace(); }
});

// initWindowControls shows the page's own title bar, and only where there
// is no other one.
//
// The desktop window on Windows has had its system frame removed, and
// these buttons are what went with it — so the test for "should they be
// here" is whether the window that removed it bound the function they
// call. A browser tab has never seen lcWindowCommand and gets nothing;
// the macOS window keeps its real title bar, and its traffic lights.
function initWindowControls() {
  if (typeof window.lcWindowCommand !== 'function') return;
  windowBarEl.hidden = false;
  windowEdgesEl.hidden = false;
  windowMinimizeBtn.addEventListener('click', () => window.lcWindowCommand('minimize'));
  windowMaximizeBtn.addEventListener('click', () => window.lcWindowCommand('maximize'));
  windowCloseBtn.addEventListener('click', () => window.lcWindowCommand('close'));

  // Moving and resizing are asked for from here rather than worked out by
  // the window itself.
  //
  // The window has no frame left to hit-test, and the page is rendered
  // into a child window of it, so a press on the page is that child's
  // message and the top-level window is never asked what is under the
  // cursor. v0.44.0 relied on it being asked: the buttons above worked,
  // because those are ordinary page clicks, and dragging the bar and
  // pulling an edge did nothing whatsoever.
  //
  // pointerdown, not click: this hands the press itself over, and the
  // window enters the same move or resize loop it would have entered from
  // its own title bar — including snapping to a screen edge.
  windowTitleEl.addEventListener('pointerdown', (e) => {
    if (e.button !== 0) return;
    e.preventDefault();
    window.lcWindowCommand('drag');
  });
  windowTitleEl.addEventListener('dblclick', () => window.lcWindowCommand('maximize'));
  for (const { edge, el } of windowEdges) {
    el.addEventListener('pointerdown', (e) => {
      if (e.button !== 0) return;
      e.preventDefault();
      window.lcWindowCommand('resize:' + edge);
    });
  }
}

async function init() {
  initWindowControls();
  initBrowserPanel();
  initSSHPanel();
  initPowerShellPanel();
  initRDPPanel();
  initAppsPanel();
  initAway();
  initTranslate();
  wireExternalLinks();
  initResizers();
  initSettings();
  wirePromptDialog();
  renderTasks();
  // Independent GETs against the same daemon — each one writes its own
  // slice of app state and renders its own pane, so there is no ordering
  // between them and no reason to pay a round-trip each in sequence
  // before the page is usable.
  await Promise.all([
    loadAgents(),
    loadCommands(),
    loadSkills(),
    loadSlashCommands(),
    loadSettings(),
    loadWorkspace(),
    loadMCPServers(),
    loadVersion(),
    loadSessions(),
  ]);
  // One deterministic status-bar render after the race settles: the bar
  // reads both the settings and the agent list, and whichever of those two
  // landed second would otherwise decide what it shows.
  renderStatusBar();
  // And the settings window, if somebody opened it before the settings
  // arrived: it was drawn from the values the page starts with.
  refreshSettingsIfOpen();
  // Likewise the browser panel: the conversation can open before the
  // setting that decides whether the panel is drawn has arrived.
  renderBrowserPanel();
  renderSSHPanel();
  renderPowerShellPanel();
  renderRDPPanel();
  renderAppsPanel();

  // The section stays collapsed by default: it is where things go to be
  // out of the way. What it does not do any more is stay unloaded, for
  // the reason two lines below.
  wireArchiveDrop();
  wireSessionDragGuard();
  // Before anything is measured, so the first layout is at the size the
  // person left it rather than at 100% for a frame.
  wireZoom();
  // The composer's height is written once and never revisited, so a page
  // that loaded before its window had a size kept whatever the zero-size
  // layout measured. See autoResizeInput.
  if (typeof window.addEventListener === 'function') {
    window.addEventListener('resize', autoResizeInput);
  }
  app.archiveOpen = !!readPref('archiveOpen');
  // Fetched once at load whether or not the section is open, because the
  // header carries a count and a count that appears only after the first
  // expand is one nobody can trust. One request, on a page that already
  // makes several here.
  await loadArchived();

  if (!app.sessions || app.sessions.length === 0) {
    await createNewSession();
  } else {
    // The one this window was last looking at, if it is still there.
    //
    // Without this a reload always landed on sessions[0], which was a
    // curiosity when the only way to reload was pressing F5 and a defect
    // once "/update" started reloading the page on its own: the update
    // finished and the person was reading a different conversation.
    const remembered = rememberedOpenSession();
    const open = app.sessions.find((s) => s.id === remembered) || app.sessions[0];
    selectSession(open.id, open.agent, open.workspace);
  }
  // A failure the helper recorded arrives on the conversation's own
  // stream, after the replay, as a recovered note: the daemon writes it
  // there once, so the page draws it at the end of what it draws without
  // fetching anything itself.
}

export const ready = init();

// Re-exports below give test/webui/harness.js one namespace to read instead
// of importing every module individually. In a browser nothing imports
// main.js by name (index.html loads it as the page's entry <script type=
// module>), so this surface exists purely for the test harness.
export { session, app } from './state.js';
export { escapeHtml, formatTime, shortenPath } from './format.js';
export { renderMarkdown, inline } from './markdown.js';
export { texToMathML, newTexDocument, texSnapshot, texAgain } from './tex.js';
export { ceToTex, puToTex } from './mhchem.js';
export { highlightCode } from './highlight.js';
export { diffLines, diffFileLines, diffMaxInputLines, editDiffForTool } from './diff.js';
export { jumpToTurn } from './transcript.js';
export { helpLines, isPlainPrompt, tryLocalCommand } from './commands.js';
export { applyEvent } from './events.js';
export { setWaiting, setConnected, rememberPrompt, historyPrev, historyNext, cancelTurn, sendMessage, autoResizeInput, getAttachedImages, clearAttachedImages, removeAttachedImage, getAttachmentsEl, handlePaste, fitWithin } from './composer.js';
export { renderTasks, renderStatusBar, renderPermissionStatus, renderAutoDelegate, renderMCPServers, setCurrentAgent } from './render.js';
export { renderSchedules, applyScheduleEvent, loadSchedules, openScheduleDetails } from './schedules.js';
export { anyModalOpen, permissionRequest, permissionSettings, delegate, workspace, renderPermissionRulesList, saveAutoDelegate } from './modals.js';
export { usageView, openUsage, closeUsage, figuresOf, totalOf } from './usage.js';
export { forkSession } from './sessions.js';
export { setPanelWidth, CENTER_MIN } from './resize.js';
export { taskView, openTaskView, closeTaskView } from './taskview.js';
export { settings, openSettings } from './settings.js';
export { renderBrowserPanel, STALE_FALLBACK_MS, pagePoint, keyEventFor, editCommandFor, modifierBits, browserShown, inGUI } from './browser.js';
export { renderSSHPanel, runStyle, keyAction, fitSize, inputPlace, sshShown, VIEWER, SCROLL_KEEP } from './ssh.js';
export { copiedText } from './clipboard.js';
export { isMac as terminalIsMac } from './termpanel.js';
export { renderPowerShellPanel, powershellShown } from './powershell.js';
export { renderRDPPanel, rdpShown } from './rdp.js';
export { renderAppsPanel, appsShown, appsPicker, POLL_MS as APPS_POLL_MS } from './apps.js';
export { POLL_MS as AWAY_POLL_MS } from './away.js';
export { fitsWith, makeRoomFor, showPanelsFor, forgetPanels, VIEWS_KEEP, SSH_BOUNDS, PS_BOUNDS } from './resize.js';
export { snapshotURL } from './transcript.js';
export { externalHref, openExternally } from './links.js';
export { linkify, splitURL } from './markdown.js';
export { importNote } from './settings.js';
export { loadSessions, renderSessionList, selectSession, deleteSessionConfirm, reorderList, landsBelow, groupLandsBelow, dropGroupOn, wireSessionDragGuard, dropSessionOn, sessionMatchesFilter, dropSessionOnGroupHeader, dropSessionToUngroupedTop, promptCreateGroup, promptRenameGroup, promptDeleteGroup, readCollapsedGroups } from './sessions.js';
export {
  openFind, closeFind, findIsOpen, stepFind, runFind, findRefresh,
  findMatches, markRange, unmark, searchableBlocks,
} from './find.js';
export { resetMCPServers, mcpResetConfirmText } from './loaders.js';
export { wireZoom, applyZoom, zoomKey, zoomWheel } from './zoom.js';
export { readPref, writePref, changePref } from './prefs.js';
export { wirePromptDialog, askText, askConfirm, anyPromptOpen } from './prompt.js';
