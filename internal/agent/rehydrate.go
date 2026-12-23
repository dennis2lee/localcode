package agent

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"localcode/internal/events"
	"localcode/internal/provider"
	"localcode/internal/tools"
)

// RehydrateAll restores every session's in-memory conversation history and
// token usage totals from its persisted event log — the piece that used to
// be missing after a daemon restart: the event log survived on disk, but
// Loop.messages/usage/cumulativeUsage are process memory and started
// empty, so a resumed session looked fine in the transcript (event replay)
// but the model had amnesia on the very next turn. Call once at startup,
// after sessions have been loaded via session.LoadAllFromDisk.
func (l *Loop) RehydrateAll() {
	// Nothing under a conversation somebody put away is replayed:
	// neither the conversation nor the background tasks and scheduled
	// runs that happened inside it, which are sessions of their own with
	// no archived flag to carry. Archiving releases the history it was
	// holding, and rebuilding it at every restart would hand it straight
	// back: a shelf that costs the same as the shelf being empty is not
	// one. Retrieving replays it.
	//
	// Replaying a session reads its own log — the child's, not the
	// parent's — so this skip is what keeps a shelved subtree's events
	// off the heap. The store decides what "under" means, because it is
	// the same question it answers when deciding which logs to read at
	// all; see Store.ShelvedIDs.
	shelved := l.Store.ShelvedIDs()
	for _, s := range l.Store.AllSessions() {
		if shelved[s.ID] {
			continue
		}
		l.RehydrateSession(s.ID)
	}
	// The logs as the start read them, images and all, were for this.
	l.Store.ForgetWhole()
}

// RehydrateSession restores one session's model history and usage totals
// from its event log. Used at startup by RehydrateAll, and by a fork,
// which writes a copy of another session's log and then needs the model
// to actually remember it.
//
// It only reads the log. A successor daemon rehydrates every session at
// startup, before it knows which ones the daemon it replaced is still
// writing, so a write from here could land in a log another process
// owns.
//
// Best-effort: a session with no events, or one whose log can't be read,
// is simply left with empty state (same as a brand-new session) rather
// than erroring — a stale or corrupt log for one session shouldn't block
// the daemon from starting.
func (l *Loop) RehydrateSession(sessionID string) {
	evs, err := l.eventsWhole(sessionID)
	if err != nil || len(evs) == 0 {
		return
	}

	// Set unconditionally, empty included. The guard used to be "only if
	// there is something to set", which reads as caution and is the bug
	// that "/clear" would have shipped with: a cleared conversation
	// rehydrates to no messages, the guard skips the call, and whatever
	// was in memory stays. Harmless at startup, where memory is empty;
	// wrong everywhere else this is called from, which now includes a
	// rewind and a session coming back off the shelf.
	//
	// Filtered, and only here. applyRewinds removes the events an undone
	// turn produced so the existing replay never sees them; rehydrateUsage
	// below reads the unfiltered log on purpose, because a rewound turn's
	// tokens were still spent and a total that forgets them is wrong in
	// the direction nobody checks.
	live := applyRewinds(evs)
	l.setHistory(sessionID, rehydrateHistory(live))
	// The conversation's own memory notes, from the same filtered log:
	// a rewound turn's notes go with it. See reduceSessionNotes.
	l.setSessionNotes(sessionID, reduceSessionNotes(live))
	l.forgetMemorySnapshot(sessionID)

	latest, haveUsage, cum := rehydrateUsage(evs)
	if haveUsage && latest.Measured > 0 {
		latest.MeasuredImages = measuredImagesOf(evs, latest.MeasuredImages)
	}

	l.mu.Lock()
	if haveUsage {
		l.usage[sessionID] = latest
	}
	if len(cum) > 0 {
		l.cumulativeUsage[sessionID] = cum
	}
	l.mu.Unlock()
}

// eventsWhole is Store.EventsWhole, or the log without the images tools
// gave back when the file they are in cannot be read: a history without
// them is better than one with nothing, which is what a takeover's re-read
// was left with. Said on stderr, as the store says a log it cannot write.
func (l *Loop) eventsWhole(sessionID string) ([]events.Event, error) {
	evs, err := l.Store.EventsWhole(sessionID)
	if err == nil {
		return evs, nil
	}
	thin, terr := l.Store.Events(sessionID, 0)
	if terr != nil {
		return nil, err
	}
	fmt.Fprintf(os.Stderr, "session %s: the images tools gave back could not be read from the log (%v); the history is rebuilt without them\n", sessionID, err)
	return thin, nil
}

// recall is RehydrateSession for a session a turn is about to start in,
// when the loop holds nothing for it: a background task's, after the
// conversation it belongs to was archived, or after a restart while it
// was. The turn started with none and the model had forgotten the task.
//
// Before the turn, and once for the turns going in a session: a second
// one, somebody typing into a scheduled run as it starts, waits for the
// first's rather than replacing what that has begun. The caller has the
// session in use.
func (l *Loop) recall(sessionID string) {
	l.mu.Lock()
	u := l.inUse[sessionID]
	l.mu.Unlock()
	u.recall.Do(func() {
		l.mu.Lock()
		_, held := l.messages[sessionID]
		_, used := l.usage[sessionID]
		l.mu.Unlock()
		if !held && !used {
			l.RehydrateSession(sessionID)
		}
	})
}

// rehydrateHistory replays a session's event log into the same
// []provider.Message shape sendWithModelText/compactHistory would have
// built live, so a restarted daemon can continue the conversation with
// full context instead of the model seeing an empty history.
//
// The event log records the transcript at a finer grain than the message
// list (individual text deltas, tool start/end pairs) — this reassembles
// one Message per "turn" the same way the original turn loop produced
// them: a user message, then for each provider.Chat iteration inside that
// turn, one assistant message (text + any tool_use blocks) followed by one
// user message of tool_result blocks, repeating until the iteration that
// ended the turn (no tool use).
//
// A TypeCompacted event with a "summary" resets history to just the
// summary message, exactly like compactHistory does live. Older logs
// written before compaction persisted its summary text (pre-v0.12) have no
// "summary" field — that marker is simply skipped, leaving the fuller
// pre-compaction history rehydrated instead of the shorter summary. Wastes
// some context on the next turn, but never a hard failure.
func rehydrateHistory(evs []events.Event) []provider.Message {
	var out []provider.Message

	// Per-iteration accumulator, reset by flush.
	var pendingText string
	var textSet bool
	var pendingToolOrder []string               // tool_use_ids started this iteration, in order
	toolName := map[string]string{}             // tool_use_id -> name, persists across the whole log
	toolInputs := map[string]string{}           // tool_use_id -> raw JSON input, filled at tool.end
	toolResults := map[string]provider.Block{}  // tool_use_id -> tool_result block, filled at tool.end
	toolImages := map[string][]provider.Block{} // tool_use_id -> the images a call attached, filled at tool.end
	var toolsDone []string                      // tool_use_ids whose tool.end has arrived this iteration, in order
	var pendingInjected []string                // messages typed mid-turn, riding out with this iteration's tool results

	// Images in the history since the last compaction, user messages' and
	// tools' alike, so the summary that replaces them can say how many it
	// left out.
	var droppedImages int

	flush := func() {
		if !textSet && len(toolsDone) == 0 {
			return
		}
		var content []provider.Block
		if pendingText != "" {
			content = append(content, provider.TextBlock(pendingText))
		}
		var resultBlocks []provider.Block
		for _, id := range toolsDone {
			input := toolInputs[id]
			if input == "" {
				input = "{}"
			}
			content = append(content, provider.Block{
				Type:      provider.BlockToolUse,
				ToolUseID: id,
				ToolName:  toolName[id],
				ToolInput: json.RawMessage(input),
			})
			resultBlocks = append(resultBlocks, toolResults[id])
		}
		// After every result, as runTools sends them. See
		// tools.Result.Images.
		for _, id := range toolsDone {
			resultBlocks = append(resultBlocks, toolImages[id]...)
			droppedImages += len(toolImages[id])
		}
		if len(content) > 0 {
			out = append(out, provider.Message{Role: provider.RoleAssistant, Content: content})
		}
		// Anything the user typed mid-turn went to the model as trailing
		// text in this same tool_result message (see takeInjected), so it
		// has to be put back there — not as a user message of its own,
		// which would leave two user messages in a row.
		for _, text := range pendingInjected {
			resultBlocks = append(resultBlocks, injectedUserBlock(text))
		}
		if len(resultBlocks) > 0 {
			out = append(out, provider.Message{Role: provider.RoleUser, Content: resultBlocks})
		}
		pendingText, textSet = "", false
		pendingToolOrder = nil
		toolsDone = nil
		pendingInjected = nil
	}

	resetPending := func() {
		pendingText, textSet = "", false
		pendingToolOrder = nil
		toolsDone = nil
		pendingInjected = nil
	}

	// A "local" user message (/usage, /compact, /config, /memory, a
	// blocked/unknown command, ...) never reached the model, so it isn't
	// part of history — and neither is the message.part.end that follows
	// it, which is just that command's own display-only echo of its
	// answer, not something the model said. skipNextReply suppresses
	// exactly that one paired reply.
	var skipNextReply bool

	// Where the debate now being replayed started in `out`, and whether
	// one is open at all. A debate cannot survive a restart, so every one
	// in a log being rebuilt has ended; what this replays is the collapse
	// that ended it. See collapsedDebate.
	debateMark, debateTask, inDebate := 0, "", false

	// A turn handed to a sub-agent (delegatePrompt), until its answer or
	// its failure. The answer is a reply like any other. The failure is
	// an error, and live that error is the turn's reply.
	delegated := false

	for _, ev := range evs {
		switch ev.Type {
		case events.TypeDelegated:
			delegated = true

		case events.TypeDebateStarted:
			// Before the debate's own first message, and after whatever
			// turn was already in flight — the tool entrance books one
			// from inside a turn, so that turn's tool call has to be in
			// `out` before the mark is taken or the collapse would eat it.
			flush()
			debateMark, inDebate = len(out), true
			// Carried so the same confirmation the live path makes can be
			// made here: the message at the mark has to be the debate's
			// own opening, or the mark is stale and nothing is collapsed.
			debateTask = dataString(ev.Data, "task")

		case events.TypeDebateEnded:
			flush()
			if inDebate {
				out = collapsedDebate(out, debateMark, debateTask)
				inDebate = false
				resetPending()
			}

		case events.TypeCompacted:
			if summary := dataString(ev.Data, "summary"); summary != "" {
				if droppedImages > 0 && !strings.Contains(summary, "image was omitted") && !strings.Contains(summary, "images were omitted") {
					summary += imageDroppedNote(droppedImages)
				}
				// The note about what the replaced messages carried is
				// stored beside the summary live and recorded on the
				// event by name. Put back from the names, so a rebuilt
				// history holds what the live one held: without it the
				// two measured 61 tokens apart over a history that
				// carried two assets, and the model after a restart was
				// not told what its summary had replaced.
				summary += carriedAssetNote(dataStrings(ev.Data, "replaced_assets"))
				out = []provider.Message{{
					Role: provider.RoleUser,
					// The same header compactHistory writes, so a restart
					// rehydrates the summary with its provenance rather
					// than as bare user text. And the same Source tag it
					// writes, so the label survives the restart: without
					// this the rebuilt block carries an empty Source, the
					// manifest folds it into the aggregate conversation
					// entry, and a summary this build's model wrote reads
					// as external content from a tool result on every
					// request after the restart.
					Content: []provider.Block{{
						Type: provider.BlockText, Text: summaryHeader + summary,
						Source: compactSummarySource,
					}},
				}}
				resetPending()
				// The debate mark stays, as it does live. The live
				// session keeps its mark through a compaction that lands
				// inside a debate and lets collapsedDebate decide by
				// content whether the mark still points at the debate's
				// opening. Dropping it here meant a debate whose first
				// round compacted at its top collapsed live and kept every
				// round, briefs included, after a restart.
				droppedImages = 0
			}

		case events.TypeCleared:
			// A barrier moves everything, the debate mark included: an
			// offset into a history that no longer exists would collapse
			// the wrong span. A compaction keeps it, because the live
			// session does and collapsedDebate confirms the mark by
			// content; a clear has no debate left to confirm it against.
			inDebate = false
			// The barrier with nothing behind it. Compaction replaces the
			// history with a summary; this replaces it with nothing, which
			// is the whole difference between the two commands.
			out = nil
			resetPending()
			droppedImages = 0
			// skipNextReply is deliberately left alone. The "/clear" line
			// itself is a local user message, which set the flag one event
			// ago so the command's own confirmation is not replayed as
			// something the model said. Clearing it here put that
			// confirmation back into the history of every restarted
			// session — a cleared conversation that came back holding one
			// assistant message reading "Cleared."

		case events.TypeUserMessage:
			// An injected message is not a turn boundary: it went to the
			// model as trailing text inside the tool_result message of
			// the iteration it landed in, so flushing here would put it
			// in a message of its own and leave two user messages in a
			// row — a shape Bedrock rejects outright.
			//
			// It is recorded when the model is handed it, which is just
			// after the last tool.end of that iteration — so by now the
			// message it belongs to has usually already been emitted, and
			// the text goes onto the end of it. pendingInjected is the
			// fallback for the other order.
			if isTrue(ev.Data["injected"]) {
				if n := len(out); n > 0 && out[n-1].Role == provider.RoleUser && len(toolsDone) == 0 {
					out[n-1].Content = append(out[n-1].Content, injectedUserBlock(dataString(ev.Data, "text")))
				} else {
					pendingInjected = append(pendingInjected, dataString(ev.Data, "text"))
				}
				continue
			}
			flush()
			delegated = false
			// A message from the person is a turn boundary, and nothing
			// started before it is still owed a result. A call the log
			// shows started and never ended, which a stream that died
			// between the two leaves behind in a log written before such
			// replies were closed on the record, would otherwise hold the
			// next turn's iterations back until they were folded into one
			// message.
			resetPending()
			if isTrue(ev.Data["local"]) {
				skipNextReply = true
				continue
			}
			skipNextReply = false
			text := dataString(ev.Data, "model_text")
			if text == "" {
				text = dataString(ev.Data, "text")
			}
			imgs := dataImages(ev.Data, "images")
			droppedImages += len(imgs)
			var content []provider.Block
			if text != "" || len(imgs) == 0 {
				content = append(content, provider.Block{
					Type: provider.BlockText, Text: text,
					Source:  dataString(ev.Data, "source"),
					Sources: dataSpans(ev.Data, "sources"),
				})
			}
			content = append(content, imgs...)
			out = append(out, provider.Message{Role: provider.RoleUser, Content: content})

		case events.TypeToolStart:
			id := dataString(ev.Data, "tool_use_id")
			toolName[id] = dataString(ev.Data, "name")
			pendingToolOrder = append(pendingToolOrder, id)

		case events.TypeError:
			// An error the turn did not recover from ended it. Inside a
			// turn the only such error that can follow a reply's start
			// is the stream dying; every other one is preceded by the
			// person's message or a tool's result, with nothing pending.
			// So a call still waiting here never ran, and it is dropped
			// as the live turn dropped it. For a log written before a
			// failed reply was closed on the record, this is the mark.
			// A recovered error (an overflow that was summarized and
			// retried, a notice) leaves the turn running, and what is
			// pending stays pending.
			if !isTrue(ev.Data["recovered"]) {
				resetPending()
				// A delegation that failed: the live history has the
				// failure as the reply to the prompt. Without it here the
				// prompt had no reply, and the next message followed it
				// as a second one from the person. Known by its text, so
				// that another error landing in the log while the
				// sub-agent works is not taken for the reply.
				if text := dataString(ev.Data, "error"); delegated && strings.HasPrefix(text, delegationFailed) {
					delegated = false
					out = append(out, provider.Message{Role: provider.RoleAssistant, Content: []provider.Block{provider.TextBlock(text)}})
				}
			}

		case events.TypeRewound:
			// The report the rewind replies with comes next. The rewind's
			// own "/rewind", the local message that would mark it, is
			// inside the range the rewind removed, so without this the
			// report came back as the model's own words: the first line
			// of a rewound conversation, which a provider that wants the
			// person to speak first refuses. (Found by review.)
			skipNextReply = true

		case events.TypeMessagePartEnd:
			if skipNextReply {
				skipNextReply = false
				resetPending()
				continue
			}
			// A reply whose stream died before it finished is on the
			// record because the model said it, and not in the history
			// because a failed response is not a turn: the live turn
			// appended nothing from it (see consumeStream), and a
			// restart must not put back what the live session refused
			// to send. The tool calls it may have started never ran, so
			// what was pending for them goes with it. A cancelled stream
			// closes cleanly and carries no mark: live, that reply is
			// kept, and so it is here.
			if isTrue(ev.Data["failed"]) {
				resetPending()
				continue
			}
			delegated = false
			pendingText = dataString(ev.Data, "text")
			textSet = true
			if len(pendingToolOrder) == 0 {
				// No tool use requested this iteration — this is the
				// turn's final assistant reply, flush immediately.
				flush()
			}

		case events.TypeToolEnd:
			id := dataString(ev.Data, "tool_use_id")
			input := dataString(ev.Data, "input")
			if input == "" {
				input = "{}"
			}
			toolInputs[id] = input
			isError, _ := ev.Data["is_error"].(bool)
			block := provider.ToolResultBlock(id, dataString(ev.Data, "content"), isError)
			// Whose material the result carried, and where. Restored so
			// a rebuilt history describes the same sources the live one
			// did; without it the manifest after a restart would name
			// one anonymous child answer where there were four.
			block.Sources = append(block.Sources, dataSources(ev.Data, "sources")...)
			toolResults[id] = block
			// Set or dropped, never left: a server that sends no ids has
			// its calls named call_0, call_1, ... in every reply, so this
			// id may be an earlier call's too, and that call's images are
			// not this result's.
			if imgs := dataImages(ev.Data, "images"); len(imgs) > 0 {
				toolImages[id] = imgs
			} else {
				delete(toolImages, id)
			}
			toolsDone = append(toolsDone, id)
			if len(toolsDone) == len(pendingToolOrder) {
				flush()
			}
		}
	}
	flush()

	return out
}

// rehydrateUsage replays TypeUsage/TypeCompacted events to reconstruct the
// latest-known usage snapshot (for context-% and auto-compact triggering)
// and the cumulative per-model totals /usage reports — the same two things
// recordUsage/addCumulativeUsage maintain live, sourced from what's already
// in the log instead.
func rehydrateUsage(evs []events.Event) (latest sessionUsage, haveUsage bool, cum map[string]modelTotals) {
	cum = map[string]modelTotals{}
	for _, ev := range evs {
		switch ev.Type {
		case events.TypeUsage:
			haveUsage = true
			latest = sessionUsage{
				InputTokens:       dataInt(ev.Data, "input_tokens"),
				OutputTokens:      dataInt(ev.Data, "output_tokens"),
				MaxContext:        dataInt(ev.Data, "max_context"),
				TPS:               dataFloat(ev.Data, "tps"),
				Measured:          dataInt(ev.Data, "measured"),
				MeasuredImages:    dataInt(ev.Data, "measured_images"),
				CachedInputTokens: dataInt(ev.Data, "cached_input_tokens"),
				MeasuredSystem:    dataInt(ev.Data, "measured_system"),
				MeasuredTools:     dataInt(ev.Data, "measured_tools"),
				Carried:           dataInt(ev.Data, "carried_output_tokens"),
			}
			_, latest.Known = ev.Data["measured_system"]
			_, latest.CarriedKnown = ev.Data["carried_output_tokens"]
			addModelTotals(cum, dataString(ev.Data, "model"), callTokensOf(ev.Data))

		case events.TypeCompacted, events.TypeCleared, events.TypeRewound, events.TypeDebateEnded:
			// setHistory drops the count live on each of these, so the
			// snapshot shouldn't carry forward past this point — but the
			// cumulative totals are never cleared by any of them, and the
			// compaction call itself is billed too (if it reported usage).
			//
			// A debate's end is in the list because the history pass
			// above collapses the rounds at that event, and the last
			// count was taken over the rounds. Kept, it would describe a
			// conversation several times the size of the one restored,
			// and the next request would be sized against it. Live, the
			// collapse goes through setHistory and the count goes with
			// it; a restart has to reach the same state.
			//
			// Every debate's end, not only one whose "collapsed" is true.
			// The history pass decides the collapse again from the history
			// it rebuilds, and that history can differ from the live one:
			// a trim the live session made to fit the window is not in
			// the log, so a mark the live session found stale can be
			// sound here, and the rounds collapse on restart where they
			// did not live. A count kept on the live session's word would
			// then describe rounds the restored history no longer holds.
			// Dropped, the next request is sized from the estimate, which
			// is the direction a missing count errs in.
			//
			// This is why the rewind filter is not applied to the usage
			// pass. The snapshot is what the context gauge shows and it is
			// right to reset; the totals are what a turn cost, and a turn
			// that was undone still cost it. A number that goes down when
			// you undo something is a number nobody can reconcile with a
			// bill.
			haveUsage = false
			if model := dataString(ev.Data, "model"); model != "" {
				addModelTotals(cum, model, callTokensOf(ev.Data))
			}

		case events.TypeError:
			// A summarization billed and failed (failedCompaction): its
			// error is the call's record. Not a change to the history,
			// so the snapshot stands.
			if model := dataString(ev.Data, "model"); model != "" {
				addModelTotals(cum, model, callTokensOf(ev.Data))
			}
		}
	}
	if len(cum) == 0 {
		cum = nil
	}
	return latest, haveUsage, cum
}

// measuredImagesOf is how many images the last count covered. A log
// written by v0.145.0 records the measurement without that number, and
// read as zero it said the count covered no images: every image in the
// history then read as appended since, and the 1,600 tokens each that
// the measurement had priced it at were taken off the text appended
// since, which hid a command's output from the compaction decision. The
// number is worked out instead from the history as it stood at that
// count, which is what the measurement was taken over.
func measuredImagesOf(evs []events.Event, recorded int) int {
	for i := len(evs) - 1; i >= 0; i-- {
		if evs[i].Type != events.TypeUsage {
			continue
		}
		if _, said := evs[i].Data["measured_images"]; said {
			return recorded
		}
		return countImages(rehydrateHistory(applyRewinds(evs[:i+1])))
	}
	return recorded
}

func addModelTotals(cum map[string]modelTotals, model string, c callTokens) {
	if model == "" {
		return
	}
	cum[model] = cum[model].add(c)
}

// callTokensOf reads what one logged call reported. A usage event names
// the whole cached prefix as cached_input_tokens, for the window, and
// the split the way it is billed as cache_read_tokens and
// cache_write_tokens. A log written before the split was recorded has
// only the first, and what it has that the split does not account for
// is counted as cached, not guessed into either column.
func callTokensOf(data map[string]any) callTokens {
	c := callTokens{
		input:      dataInt(data, "input_tokens"),
		output:     dataInt(data, "output_tokens"),
		cacheRead:  dataInt(data, "cache_read_tokens"),
		cacheWrite: dataInt(data, "cache_write_tokens"),
	}
	if rest := dataInt(data, "cached_input_tokens") - c.cacheRead - c.cacheWrite; rest > 0 {
		c.cached = rest
	}
	return c
}

func isTrue(v any) bool {
	b, _ := v.(bool)
	return b
}

// dataStrings reads a list of strings the log holds as []any.
func dataStrings(data map[string]any, key string) []string {
	items, _ := data[key].([]any)
	var out []string
	for _, it := range items {
		if s, ok := it.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

func dataString(data map[string]any, key string) string {
	if data == nil {
		return ""
	}
	s, _ := data[key].(string)
	return s
}

// dataInt handles both same-process event data (real Go int, since
// Store.Append keeps the map as-is in memory) and disk-restored data (all
// numbers become float64 once round-tripped through JSON).
func dataInt(data map[string]any, key string) int {
	if data == nil {
		return 0
	}
	switch v := data[key].(type) {
	case int:
		return v
	case float64:
		return int(v)
	// Read in the process that wrote it, the value is still the type it
	// was written as. A checkpoint's mode is a uint32, and reading it as
	// 0 put every file a rewind restored back as 0644: a 0600 key file
	// readable by everyone, a script no longer executable. (Found by
	// review.)
	case uint32:
		return int(v)
	case int64:
		return int(v)
	case uint64:
		return int(v)
	default:
		return 0
	}
}

func dataFloat(data map[string]any, key string) float64 {
	if data == nil {
		return 0
	}
	switch v := data[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	default:
		return 0
	}
}

// dataSources reads the recorded source spans out of an event's data,
// which arrive as []any of maps after a round trip through JSON. A span
// that will not parse is skipped rather than guessed at: an entry with
// the wrong offsets would describe the wrong words.
func dataSources(data map[string]any, key string) []provider.BlockSource {
	raw, ok := data[key].([]any)
	if !ok {
		// Read in the process that wrote it, the slice is still the
		// tool's own type, and a rewind or a fork rebuilt the history
		// without the spans. (Found by review.)
		typed, ok := data[key].([]tools.ResultSource)
		if !ok {
			return nil
		}
		var out []provider.BlockSource
		for _, s := range typed {
			if s.ID != "" {
				out = append(out, provider.BlockSource{ID: "child.result." + s.ID, From: s.From, To: s.To})
			}
		}
		return out
	}
	var out []provider.BlockSource
	for _, v := range raw {
		m, ok := v.(map[string]any)
		if !ok {
			continue
		}
		id, _ := m["ID"].(string)
		if id == "" {
			id, _ = m["id"].(string)
		}
		from, fok := numberField(m, "From", "from")
		to, tok := numberField(m, "To", "to")
		if id == "" || !fok || !tok {
			continue
		}
		out = append(out, provider.BlockSource{ID: "child.result." + id, From: from, To: to})
	}
	return out
}

// dataSpans reads recorded spans whose ids are already complete, which
// is how an expanded command's own segments are written.
func dataSpans(data map[string]any, key string) []provider.BlockSource {
	raw, ok := data[key].([]any)
	if !ok {
		if already, ok := data[key].([]provider.BlockSource); ok {
			return already
		}
		return nil
	}
	var out []provider.BlockSource
	for _, v := range raw {
		m, ok := v.(map[string]any)
		if !ok {
			continue
		}
		id, _ := m["id"].(string)
		if id == "" {
			id, _ = m["ID"].(string)
		}
		from, fok := numberField(m, "from", "From")
		to, tok := numberField(m, "to", "To")
		if id == "" || !fok || !tok {
			continue
		}
		out = append(out, provider.BlockSource{ID: id, From: from, To: to})
	}
	return out
}

// numberField reads an integer that JSON round-tripped into a float64.
func numberField(m map[string]any, names ...string) (int, bool) {
	for _, name := range names {
		if f, ok := m[name].(float64); ok {
			return int(f), true
		}
		if i, ok := m[name].(int); ok {
			return i, true
		}
	}
	return 0, false
}

// dataImages extracts and decodes image blocks attached to a user message.
func dataImages(data map[string]any, key string) []provider.Block {
	raw, ok := data[key]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case []events.Image:
		var out []provider.Block
		for _, img := range v {
			if provider.SupportedImageMediaType(img.MediaType) {
				out = append(out, provider.Block{Type: provider.BlockImage, MediaType: img.MediaType, Data: img.Data})
			}
		}
		return out
	case []provider.Block:
		var out []provider.Block
		for _, b := range v {
			if b.Type == provider.BlockImage && provider.SupportedImageMediaType(b.MediaType) {
				out = append(out, b)
			}
		}
		return out
	case []map[string]any:
		var out []provider.Block
		for _, it := range v {
			mediaType, _ := it["media_type"].(string)
			if mediaType == "" {
				mediaType, _ = it["MediaType"].(string)
			}
			if !provider.SupportedImageMediaType(mediaType) {
				continue
			}
			var dataBytes []byte
			switch rawData := it["data"].(type) {
			case string:
				decoded, err := base64.StdEncoding.DecodeString(rawData)
				if err == nil {
					dataBytes = decoded
				}
			case []byte:
				dataBytes = rawData
			}
			if dataBytes == nil {
				switch rawData := it["Data"].(type) {
				case string:
					decoded, err := base64.StdEncoding.DecodeString(rawData)
					if err == nil {
						dataBytes = decoded
					}
				case []byte:
					dataBytes = rawData
				}
			}
			if dataBytes != nil {
				out = append(out, provider.Block{Type: provider.BlockImage, MediaType: mediaType, Data: dataBytes})
			}
		}
		return out
	case []any:
		var out []provider.Block
		for _, item := range v {
			switch it := item.(type) {
			case events.Image:
				if provider.SupportedImageMediaType(it.MediaType) {
					out = append(out, provider.Block{Type: provider.BlockImage, MediaType: it.MediaType, Data: it.Data})
				}
			case provider.Block:
				if it.Type == provider.BlockImage && provider.SupportedImageMediaType(it.MediaType) {
					out = append(out, it)
				}
			case map[string]any:
				mediaType, _ := it["media_type"].(string)
				if mediaType == "" {
					mediaType, _ = it["MediaType"].(string)
				}
				if !provider.SupportedImageMediaType(mediaType) {
					continue
				}
				var dataBytes []byte
				switch rawData := it["data"].(type) {
				case string:
					decoded, err := base64.StdEncoding.DecodeString(rawData)
					if err == nil {
						dataBytes = decoded
					}
				case []byte:
					dataBytes = rawData
				}
				if dataBytes == nil {
					switch rawData := it["Data"].(type) {
					case string:
						decoded, err := base64.StdEncoding.DecodeString(rawData)
						if err == nil {
							dataBytes = decoded
						}
					case []byte:
						dataBytes = rawData
					}
				}
				if dataBytes != nil {
					out = append(out, provider.Block{Type: provider.BlockImage, MediaType: mediaType, Data: dataBytes})
				}
			}
		}
		return out
	}
	return nil
}
