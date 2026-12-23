package events

import (
	"slices"
	"strings"
	"time"
)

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
	out, _ := collapse(evs, false)
	return out
}

// Fragment is one of the message.part.delta events a kept delta stands
// for: its number, its time, and where its text ends in the joined text.
type Fragment struct {
	Seq       uint64
	Timestamp time.Time
	End       int
}

// CollapseKeepingFragments is CollapseFinishedDeltas for a log that is
// held in place of evs. With the result it gives, for each delta kept in
// the place of a reply's fragments, by its index in the result, the
// fragments it stands for: what a reader that had some of them is still
// owed can then be told (Rest).
func CollapseKeepingFragments(evs []Event) ([]Event, map[int][]Fragment) {
	return collapse(evs, true)
}

// Rest is the delta that stands for the fragments of joined numbered
// after since: what CollapseFinishedDeltas made of the events after since
// when every fragment was in them. It has the first such fragment's number
// and time. False when no fragment comes after since.
func Rest(joined Event, frags []Fragment, since uint64) (Event, bool) {
	text, _ := joined.Data["text"].(string)
	var rest strings.Builder
	found, from := false, 0
	for _, f := range frags {
		if f.End < from || f.End > len(text) {
			return Event{}, false
		}
		if f.Seq > since {
			if !found {
				joined.Seq, joined.Timestamp, found = f.Seq, f.Timestamp, true
			}
			rest.WriteString(text[from:f.End])
		}
		from = f.End
	}
	if !found {
		return Event{}, false
	}
	joined.Data = map[string]any{"text": rest.String()}
	return joined, true
}

type joinedReply struct {
	text  string
	frags []Fragment
}

func collapse(evs []Event, keep bool) ([]Event, map[int][]Fragment) {
	lastEnd := -1
	for i, ev := range evs {
		if ev.Type == TypeMessagePartEnd {
			lastEnd = i
		}
	}
	if lastEnd < 0 {
		return evs, nil
	}
	// The first delta of each finished reply a tool.start interrupts,
	// and the text of its fragments joined.
	opens := map[int]joinedReply{}
	first, tool := -1, false
	var text strings.Builder
	var frags []Fragment
	for i := 0; i <= lastEnd; i++ {
		switch evs[i].Type {
		case TypeMessagePartDelta:
			if first < 0 {
				first = i
				text.Reset()
				frags = frags[:0]
			}
			s, _ := evs[i].Data["text"].(string)
			text.WriteString(s)
			if keep {
				frags = append(frags, Fragment{evs[i].Seq, evs[i].Timestamp, text.Len()})
			}
		case TypeToolStart:
			tool = first >= 0
		case TypeMessagePartEnd:
			if first >= 0 && tool && text.Len() > 0 {
				opens[first] = joinedReply{text.String(), slices.Clone(frags)}
			}
			first, tool = -1, false
		case TypeUserMessage, TypeTurnDone, TypeTurnCancelled:
			first, tool = -1, false
		}
	}
	var kept map[int][]Fragment
	out := make([]Event, 0, len(evs))
	for i, ev := range evs {
		if i < lastEnd && ev.Type == TypeMessagePartDelta {
			open, ok := opens[i]
			if !ok {
				continue
			}
			// A new map: the event is the store's, shared with every
			// other reader of the log.
			ev.Data = map[string]any{"text": open.text}
			if keep {
				if kept == nil {
					kept = map[int][]Fragment{}
				}
				kept[len(out)] = open.frags
			}
		}
		out = append(out, ev)
	}
	return out, kept
}
