package appctl

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// What a connected window's calls share on every platform: the budgets
// of a read, the quiet periods that keep the model's input away from the
// person's, and the check of the pages a browser window shows.

// Budgets for a read, as the design sets them.
const (
	defaultReadNodes = 300
	maxReadNodes     = 800
	readTextBudget   = 24 * 1024
	maxNameRunes     = 400
	maxValueRunes    = 4000
	maxTextRunes     = 16 * 1024
	maxFindResults   = 50
	findVisitBudget  = 4000
	readVisitBudget  = 6000
	maxDepth         = 64

	// documentWait is how long the first read of a browser window waits
	// for its document: Chromium turns accessibility on when a client
	// first asks, and the page's tree arrives a moment later.
	documentWait = 5 * time.Second
	// maxSiblings bounds the children of one element a document search
	// looks at: a list of tens of thousands is not where a page is.
	maxSiblings = 500
	// maxDocumentDepth and maxDocumentVisits bound a document search's
	// walk: below that depth, or past that many elements, it is cut short.
	maxDocumentDepth  = 16
	maxDocumentVisits = 1500
	// minDocumentSide is the smallest a document is to count as a page
	// the window shows: a page a person can see, read or click.
	minDocumentSide = 16

	// fingerprintBudget bounds one look at what an action changed, so
	// the report of an action cannot outlast the action.
	fingerprintBudget = 1500 * time.Millisecond

	// workingQuiet is how long after the person's own input in the app
	// the model's input and actions are refused: they are working in it.
	workingQuiet = 10 * time.Second
	// frontQuiet is how long the person must have left the computer
	// alone before the model may bring a window to the front, unless the
	// action asks for longer (WithFrontQuiet).
	frontQuiet = 3 * time.Second

	// chunkPause lets the app take one chunk of input before the next is
	// checked and sent.
	chunkPause = 15 * time.Millisecond
	// inputLockWait is how long an action waits for another app's action
	// to end before it gives up.
	inputLockWait = 15 * time.Second
)

// errDocumentsCut refuses a browser window whose pages could not all be
// found: a check over some of them is no check.
var errDocumentsCut = fmt.Errorf("%w: the window has more parts than localcode looks through for its pages, so they could not all be checked", ErrRefused)

// errNotConnected is a call on a target after Close.
var errNotConnected = errors.New("the app is no longer connected")

// errClosed is a call on, or still running when, the connection closed.
var errClosed = fmt.Errorf("%w: %v", ErrGone, errNotConnected)

// allowAddressForTest is one of this computer's own network addresses
// the end-to-end test serves its chat page on, taken off the addresses
// a browser's tab is refused on. Every page this computer serves is
// refused otherwise, and the test needs one it may act in; loopback
// stays refused whatever this holds.
var allowAddressForTest atomic.Pointer[string]

// hostCache keeps, for a connection, which host names resolve to this
// computer.
type hostCache struct {
	mu sync.Mutex
	m  map[string]dnsAnswer
}

type dnsAnswer struct {
	local bool
	at    time.Time
}

// pagesRefusal refuses a browser window any of whose shown pages is not
// an address the model may see or act on: urls are the active tab's
// address first, then each page beside it. local are this computer's
// names and addresses.
func (c *hostCache) pagesRefusal(urls, local []string) error {
	if allowed := allowAddressForTest.Load(); allowed != nil {
		kept := make([]string, 0, len(local))
		for _, l := range local {
			if l != *allowed {
				kept = append(kept, l)
			}
		}
		local = kept
	}
	for i, raw := range urls {
		subject := "the active tab"
		if i > 0 {
			subject = paneSubject
		}
		if why := urlRefusal(raw, local, subject); why != "" {
			return fmt.Errorf("%w: %s", ErrRefused, why)
		}
		if u, _ := url.Parse(raw); u != nil {
			if host := HostOfURL(u); host != "" && c.resolvesHere(host) {
				return fmt.Errorf("%w: the host %s of a page this window shows is this computer, where localcode itself is served", ErrRefused, host)
			}
		}
	}
	return nil
}

// resolvesHere reports whether a host name resolves to this machine: a
// name that points at 127.0.0.1 reaches the daemon as surely as
// "localhost" does. Answers are kept for 30 seconds; a name that does
// not resolve within the bound is taken as not this machine, since the
// browser could not reach it either.
func (c *hostCache) resolvesHere(host string) bool {
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}
	if _, ok := browserIP(host); ok {
		return false
	}
	c.mu.Lock()
	if a, ok := c.m[host]; ok && time.Since(a.at) < 30*time.Second {
		c.mu.Unlock()
		return a.local
	}
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	local := false
	if err == nil {
		mine := LocalAddresses()
		for _, a := range addrs {
			a = a.Unmap()
			if localIP(a) {
				local = true
			}
			for _, m := range mine {
				if a == m {
					local = true
				}
			}
		}
	}
	c.mu.Lock()
	if c.m == nil {
		c.m = map[string]dnsAnswer{}
	}
	c.m[host] = dnsAnswer{local: local, at: time.Now()}
	c.mu.Unlock()
	return local
}

// cut shortens s to at most n characters, marking the cut.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + "…"
}

// frontQuietKey keeps in an action's context a longer quiet than
// frontQuiet (WithFrontQuiet).
type frontQuietKey struct{}

// WithFrontQuiet asks the action run with ctx to bring its window to the
// front only after the person has left the keyboard and mouse alone for
// d, when d is longer than frontQuiet. It is checked where the front is
// taken, after everything before it that can take seconds (the address
// check, the plan, waiting for another app's action): the apps tool asks
// for PersonQuiet while its conversation is not shown.
func WithFrontQuiet(ctx context.Context, d time.Duration) context.Context {
	return context.WithValue(ctx, frontQuietKey{}, d)
}

// frontQuietOf is the quiet an action with ctx needs before it takes
// the front.
func FrontQuietOf(ctx context.Context) time.Duration {
	if d, ok := ctx.Value(frontQuietKey{}).(time.Duration); ok && d > frontQuiet {
		return d
	}
	return frontQuiet
}
