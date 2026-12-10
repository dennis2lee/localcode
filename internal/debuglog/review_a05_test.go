package debuglog

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// Sink.Close checks s.f == nil outside s.mu, causing a data race under -race
// and returning os.ErrInvalid on concurrent Close().
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestTwoClosesAtOnceBothSucceed(t *testing.T) {
	for iter := 0; iter < 50; iter++ {
		sink, err := Create(t.TempDir(), "s1", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		errs := make([]error, 2)
		start := make(chan struct{})
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				<-start
				errs[idx] = sink.Close()
			}(i)
		}
		close(start)
		wg.Wait()
		for i, e := range errs {
			if e != nil {
				t.Fatalf("iter %d: concurrent Close[%d] returned error: %v", iter, i, e)
			}
		}
	}
}

// Transport.RoundTrip logs req.URL.String() verbatim, leaking URL userinfo passwords
// and query credentials into the debug log file.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestTheDebugLogRedactsCredentialsInTheURL(t *testing.T) {
	u, err := url.Parse("https://api.example.test/v1/chat/completions?api-key=secret-query-key-999")
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("alice", "super-secret-url-pass")

	sink, err := Create(t.TempDir(), "s1", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rt := Transport{Base: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader("ok")),
		}, nil
	})}
	req, err := http.NewRequestWithContext(With(context.Background(), sink), http.MethodPost, u.String(), strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := rt.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	io.ReadAll(resp.Body)
	resp.Body.Close()
	sink.Close()

	data, err := os.ReadFile(sink.Path())
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if strings.Contains(got, "super-secret-url-pass") {
		t.Errorf("debug log leaked URL userinfo password:\n%s", got)
	}
	if strings.Contains(got, "secret-query-key-999") {
		t.Errorf("debug log leaked query-parameter credential:\n%s", got)
	}
}

// writef does not update s.last, so when exchange 1 finishes while exchange 2 was last
// writing, exchange 2's next chunk is written without a "==== 2 (continued)" marker.
//
// That was the defect before the fix; this test keeps it fixed. (Found by review.)
func TestAChunkAfterAnotherExchangesEndIsMarkedContinued(t *testing.T) {
	sink, err := Create(t.TempDir(), "s1", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	b1 := &teeBody{r: io.NopCloser(strings.NewReader("ONE")), s: sink, n: 1, start: time.Now()}
	b2 := &teeBody{r: io.NopCloser(strings.NewReader("TWO_PART1_TWO_PART2")), s: sink, n: 2, start: time.Now()}

	buf := make([]byte, 9)
	_, _ = b1.Read(buf) // writes "ONE", s.last=1
	_, _ = b2.Read(buf) // writes "==== 2 (continued)\nTWO_PART1", s.last=2
	_, _ = b1.Read(buf) // hits io.EOF -> writes "==== 1 end, ...\n\n" via writef, leaving s.last=2!
	_, _ = b2.Read(buf) // writes "_TWO_PART" with NO "==== 2 (continued)" marker!
	b1.Close()
	b2.Close()

	data, err := os.ReadFile(sink.Path())
	sink.Close()
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	idxEnd := strings.Index(got, "==== 1 end")
	if idxEnd < 0 {
		t.Fatalf("missing exchange 1 end marker:\n%s", got)
	}
	afterEnd := got[idxEnd:]
	if !strings.Contains(afterEnd, "==== 2 (continued)") {
		t.Fatalf("exchange 2 continued after exchange 1 end marker without a continued header:\n%s", got)
	}
}
