package browser

import (
	"slices"
	"testing"
	"time"
)

// A settle that looked for strangers looks at the conversation again
// before it puts anything in front: the browser's word of a new page,
// read while the look waited on the browser, claims the page, and the tab
// put in front then covered it.
func TestASettleLooksAgainAfterItsLook(t *testing.T) {
	sb, let := newScriptedBrowser(t, nil, map[string][]int{"Target.getTargets": {1}})
	sb.answers("Target.getTargets", map[string]any{"targetInfos": []map[string]any{
		{"targetId": "A", "type": "page"}, {"targetId": "B", "type": "page"},
	}})
	m, p := managerOn(sb)
	done := make(chan struct{})
	go func() { m.settle("c1")(); close(done) }()
	sb.waitHeld(t, "Target.getTargets#1")
	m.created(p, "A", "B")
	let["Target.getTargets"][1]()
	<-done
	if slices.Contains(sb.fronted(), "A") {
		t.Errorf("the opener was put in front while the page it opened waited: %v", sb.fronted())
	}
}

// A settle put off for a stranger does nothing when its time comes if the
// conversation was settled since: that settle looked again, and this one,
// which does not look, would put the tab in front over a page opened
// since and not heard of yet.
func TestAPutOffSettleIsDroppedWhenAnotherCameFirst(t *testing.T) {
	sb, _ := newScriptedBrowser(t, nil, nil)
	sb.answers("Target.getTargets", map[string]any{"targetInfos": []map[string]any{
		{"targetId": "A", "type": "page"}, {"targetId": "X", "type": "page"},
	}})
	sb.answers("Browser.getWindowForTarget", map[string]any{"windowId": 1})
	m, _ := managerOn(sb)
	m.settle("c1")()
	if got := sb.fronted(); len(got) != 0 {
		t.Fatalf("a tab was put in front beside a stranger: %v", got)
	}
	// X turns out to be a tab of the conversation's, and it settles again.
	m.mu.Lock()
	m.convs["c1"].tabs = append(m.convs["c1"].tabs, &Tab{conn: sb.conn, targetID: "X", session: "sX"})
	m.mu.Unlock()
	m.settle("c1")()
	if got := sb.fronted(); len(got) != 1 || got[0] != "A" {
		t.Fatalf("put in front: %v, want A once", got)
	}
	time.Sleep(strangerWait + 500*time.Millisecond)
	if got := sb.fronted(); len(got) != 1 {
		t.Errorf("the put-off settle ran after another: %v", got)
	}
}
