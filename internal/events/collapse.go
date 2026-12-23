package events

import "strings"

// CollapseFinishedDeltas removes the streamed text fragments of replies
// that have already finished.
//
// A model reply arrives as one message.part.delta per few characters and
// ends with a message.part.end carrying the whole text — so for any reply
// that is over, every delta in the log is a slice of a string that is
// about to be sent again in full. Replaying them cost the client one
// markdown re-render and one relayout per fragment, for text it then
// replaced.
//
// Only the deltas of *finished* replies go. The ones after the last
// message.part.end belong to a reply still streaming, where they are the
// only text there is — that is what makes re-opening a conversation while
// the model is mid-sentence show the sentence so far rather than nothing.
//
// A finished reply that asked for a tool keeps one delta, in the place of
// its first, carrying every fragment of it in evs joined. The message's
// tool.start events are logged before its message.part.end, so with every
// delta gone the first sign of the reply was its end, below the tool
// lines: a conversation re-opened showed each tool call above the
// sentence that introduced it. The one delta opens the reply where it
// began, and the end then writes the whole text into it.
//
// The fragments joined, not the end's text: a client resuming from a
// ?since= or a Last-Event-ID in the middle of the reply already drew the
// fragments before it, and a delta carrying the whole reply would be
// appended to them. And a prompt or the end of a turn starts over: a
// reply whose end never came (a log from before the daemon always wrote
// one, or a daemon that stopped mid-stream) is not the start of the next
// reply, and the next reply's text written into it drew that reply twice.
func CollapseFinishedDeltas(evs []Event) []Event {
	lastEnd := -1
	for i, ev := range evs {
		if ev.Type == TypeMessagePartEnd {
			lastEnd = i
		}
	}
	if lastEnd < 0 {
		return evs
	}
	// The first delta of each finished reply a tool.start interrupts,
	// and the text of its fragments joined.
	opens := map[int]string{}
	first, tool := -1, false
	var text strings.Builder
	for i := 0; i <= lastEnd; i++ {
		switch evs[i].Type {
		case TypeMessagePartDelta:
			if first < 0 {
				first = i
				text.Reset()
			}
			s, _ := evs[i].Data["text"].(string)
			text.WriteString(s)
		case TypeToolStart:
			tool = first >= 0
		case TypeMessagePartEnd:
			if first >= 0 && tool && text.Len() > 0 {
				opens[first] = text.String()
			}
			first, tool = -1, false
		case TypeUserMessage, TypeTurnDone, TypeTurnCancelled:
			first, tool = -1, false
		}
	}
	out := make([]Event, 0, len(evs))
	for i, ev := range evs {
		if i < lastEnd && ev.Type == TypeMessagePartDelta {
			text, ok := opens[i]
			if !ok {
				continue
			}
			// A new map: the event is the store's, shared with every
			// other reader of the log.
			ev.Data = map[string]any{"text": text}
		}
		out = append(out, ev)
	}
	return out
}
