//go:build darwin

package appctl

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// An action asked for a longer quiet (WithFrontQuiet) is checked for it
// where the front is taken, after the address check, the plan and the
// fingerprint, which can take seconds: the person typing in another app
// meanwhile, five seconds before the front would be taken, stops input
// that needs ten.
func TestTheFrontIsTakenOnlyAfterTheQuietTheActionAskedFor(t *testing.T) {
	for _, c := range []struct {
		name  string
		quiet time.Duration
		taken bool
	}{
		{"the usual quiet", 0, true},
		{"the out-of-sight quiet", PersonQuiet, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newFakeMac(t)
			tg := w.target
			tg.browser = true
			page := w.page("https://example.com/")
			w.kids(tg.win, page)
			// Another app is in front.
			other := w.element("AXApplication")
			w.pids[other] = tg.pid + 1
			var sys uintptr
			for el, m := range w.attrs {
				if m["AXFocusedApplication"] != 0 {
					sys = el
					break
				}
			}
			w.attrs[sys]["AXFocusedApplication"] = other
			set := axSetAttributeValue
			fakeSwap(t, &axSetAttributeValue, func(el, attr, val uintptr) int32 {
				if el == tg.app && goStr(attr) == "AXFrontmost" {
					w.attrs[sys]["AXFocusedApplication"] = tg.app
				}
				return set(el, attr, val)
			})
			tg.b.watch.mu.Lock()
			tg.b.watch.in = map[uint32]time.Time{}
			tg.b.watch.last = time.Now().Add(-time.Minute)
			tg.b.watch.count = uint64(w.count)
			tg.b.watch.front = 999
			tg.b.watch.mu.Unlock()
			// The person types in the other app while the address is
			// checked: five seconds before the front would be taken.
			var typed atomic.Bool
			multi := axCopyMultipleAttributeValues
			fakeSwap(t, &axCopyMultipleAttributeValues, func(el, a uintptr, opts uint32, out *uintptr) int32 {
				if el == page && typed.CompareAndSwap(false, true) {
					w.count++
					tg.b.watch.mu.Lock()
					tg.b.watch.count = uint64(w.count)
					tg.b.watch.last = time.Now().Add(-5 * time.Second)
					tg.b.watch.in[999] = tg.b.watch.last
					tg.b.watch.mu.Unlock()
				}
				return multi(el, a, opts, out)
			})
			ctx := context.Background()
			if c.quiet > 0 {
				ctx = WithFrontQuiet(ctx, c.quiet)
			}
			_, err := tg.Pointer(ctx, Pointer{Kind: "click", X: 100, Y: 100}, true)
			if !typed.Load() {
				t.Fatal("the address was not checked before the front was taken")
			}
			if c.taken {
				if err != nil || len(w.posted) == 0 {
					t.Errorf("five seconds after the person, with the usual quiet: %v, posted %d", err, len(w.posted))
				}
				return
			}
			if !errors.Is(err, ErrBusy) || len(w.posted) != 0 {
				t.Errorf("five seconds after the person, asked for %s: %v, posted %d", c.quiet, err, len(w.posted))
			}
			if w.attrs[sys]["AXFocusedApplication"] != other {
				t.Error("the front was taken")
			}
		})
	}
}
