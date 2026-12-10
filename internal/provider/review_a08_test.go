package provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func hi() []Message { return []Message{{Role: RoleUser, Content: []Block{TextBlock("hi")}}} }

// The Anthropic key travels in x-api-key, which Go copies onto a redirect
// to any host: only Authorization and cookies are its own to strip.
func TestTheAnthropicKeyDoesNotFollowARedirectToAnotherHost(t *testing.T) {
	for _, c := range []struct {
		to   string
		kept bool
	}{
		{"https://elsewhere.example.com/v1/messages", false},
		{"https://api.anthropic.com/v2/messages", true}, // the control: the same host keeps it
	} {
		var got string
		p := NewAnthropicDirect("sk-ant-secret-key-99999999")
		p.BaseURL = "https://api.anthropic.com"
		p.Client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/v1/messages" && r.URL.Host == "api.anthropic.com" {
				return &http.Response{StatusCode: http.StatusTemporaryRedirect, Header: http.Header{"Location": {c.to}},
					Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
			}
			got = r.Header.Get("x-api-key")
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}},
				Body: io.NopCloser(strings.NewReader("data: {\"type\":\"message_stop\"}\n\n")), Request: r}, nil
		})
		ch, err := p.Chat(context.Background(), ChatRequest{Model: "claude-sonnet-4-5", MaxTokens: 16, Messages: hi()})
		if err != nil {
			t.Fatalf("%s: %v", c.to, err)
		}
		for range ch {
		}
		if (got != "") != c.kept {
			t.Errorf("redirected to %s, the key arrived: %v", c.to, got != "")
		}
	}
}

// An endpoint's refusal can quote the key or a header value it was sent,
// and the error is shown and kept in the conversation's log.
func TestARefusalDoesNotRepeatTheKey(t *testing.T) {
	const (
		key    = "sk-very-secret-token-1234567890"
		header = "team-secret-header-value-abcdef"
	)
	refusing := func(body string) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, body)
		}))
		t.Cleanup(srv.Close)
		return srv.URL
	}
	check := func(name string, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s: no error", name)
		}
		if strings.Contains(err.Error(), key) || strings.Contains(err.Error(), header) {
			t.Errorf("%s repeats what it was sent: %s", name, err)
		}
		if !strings.Contains(err.Error(), "[the key]") {
			t.Errorf("%s does not say what was left out: %s", name, err)
		}
	}

	oa := NewOpenAICompat(refusing(fmt.Sprintf(`{"error":"invalid token %s with team key %s"}`, key, header)), key)
	oa.Headers = map[string]string{"X-Team-Key": header}
	_, err := oa.Chat(context.Background(), ChatRequest{Model: "m", Messages: hi()})
	check("openai-compat", err)
	// localcode doctor's request, and the model list a key check reads.
	_, err = oa.RawChat(context.Background(), []byte(`{}`))
	check("openai-compat doctor", err)
	if _, status, detail, err := oa.ModelList(context.Background()); err != nil || status != http.StatusUnauthorized {
		t.Fatalf("model list: %d %v", status, err)
	} else {
		check("openai-compat model list", errors.New(detail))
	}

	an := NewAnthropicDirect(key)
	an.BaseURL = refusing(fmt.Sprintf(`{"error":{"message":"bad key %s / header %s"}}`, key, header))
	an.Headers = map[string]string{"X-Team-Key": header}
	_, err = an.Chat(context.Background(), ChatRequest{Model: "claude-sonnet-4-5", MaxTokens: 16, Messages: hi()})
	check("anthropic", err)

	// And an error the Anthropic stream sends after it began.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: {\"type\":\"error\",\"error\":{\"type\":\"authentication_error\",\"message\":\"rejected %s\"}}\n\n", key)
	}))
	defer srv.Close()
	an.BaseURL = srv.URL
	ch, err := an.Chat(context.Background(), ChatRequest{Model: "claude-sonnet-4-5", MaxTokens: 16, Messages: hi()})
	if err != nil {
		t.Fatal(err)
	}
	var streamErr error
	for ev := range ch {
		if ev.Type == EventError {
			streamErr = ev.Err
		}
	}
	check("anthropic stream", streamErr)
}

func streamed(t *testing.T, start func() (<-chan StreamEvent, error)) (text string, calls []StreamEvent, failure error) {
	t.Helper()
	ch, err := start()
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for ev := range ch {
		switch ev.Type {
		case EventTextDelta:
			b.WriteString(ev.TextDelta)
		case EventToolUseEnd:
			calls = append(calls, ev)
		case EventError:
			failure = ev.Err
		}
	}
	return b.String(), calls, failure
}

func sseServer(t *testing.T, lines ...string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, l := range lines {
			fmt.Fprint(w, l+"\n\n")
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// "data:" with no space after it is a data line too. Spring's encoder,
// among others, writes it that way.
func TestADataLineWithoutASpaceIsRead(t *testing.T) {
	for _, sp := range []string{"", " "} {
		url := sseServer(t, "data:"+sp+`{"choices":[{"delta":{"content":"hello"},"finish_reason":"stop"}]}`, "data:"+sp+"[DONE]")
		text, _, _ := streamed(t, func() (<-chan StreamEvent, error) {
			return NewOpenAICompat(url, "").Chat(context.Background(), ChatRequest{Model: "m", Messages: hi()})
		})
		if text != "hello" {
			t.Errorf("openai-compat, space %q: %q", sp, text)
		}

		an := NewAnthropicDirect("k")
		an.BaseURL = sseServer(t,
			"data:"+sp+`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hello"}}`,
			"data:"+sp+`{"type":"message_delta","delta":{"stop_reason":"end_turn"}}`)
		text, _, _ = streamed(t, func() (<-chan StreamEvent, error) {
			return an.Chat(context.Background(), ChatRequest{Model: "claude-sonnet-4-5", MaxTokens: 16, Messages: hi()})
		})
		if text != "hello" {
			t.Errorf("anthropic, space %q: %q", sp, text)
		}
	}
}

// An error a server sends after the stream began is the turn's failure,
// not a reply that said nothing.
func TestAnErrorInsideTheStreamIsAFailure(t *testing.T) {
	for _, body := range []string{
		`{"error":{"message":"upstream overloaded","type":"server_error"}}`,
		`{"error":"upstream overloaded"}`,
	} {
		url := sseServer(t, "data: "+body)
		_, _, failure := streamed(t, func() (<-chan StreamEvent, error) {
			return NewOpenAICompat(url, "").Chat(context.Background(), ChatRequest{Model: "m", Messages: hi()})
		})
		if failure == nil || !strings.Contains(failure.Error(), "upstream overloaded") {
			t.Errorf("%s: %v", body, failure)
		}
	}
	// The control: a chunk with "error": null is an ordinary chunk.
	url := sseServer(t, `data: {"error":null,"choices":[{"delta":{"content":"fine"},"finish_reason":"stop"}]}`, "data: [DONE]")
	text, _, failure := streamed(t, func() (<-chan StreamEvent, error) {
		return NewOpenAICompat(url, "").Chat(context.Background(), ChatRequest{Model: "m", Messages: hi()})
	})
	if failure != nil || text != "fine" {
		t.Errorf("error null: %q %v", text, failure)
	}
}

// A server that leaves "index" out of its tool calls still sends two
// calls as two: a new id is a new call, and a delta with no id goes on
// the call before.
func TestToolCallsWithoutAnIndexStayApart(t *testing.T) {
	url := sseServer(t,
		`data: {"choices":[{"delta":{"tool_calls":[{"id":"call_a","type":"function","function":{"name":"read_file","arguments":"{\"path\":"}}]}}]}`,
		`data: {"choices":[{"delta":{"tool_calls":[{"function":{"arguments":"\"a.go\"}"}}]}}]}`,
		`data: {"choices":[{"delta":{"tool_calls":[{"id":"call_b","type":"function","function":{"name":"glob","arguments":"{\"pattern\":\"*.go\"}"}}]},"finish_reason":"tool_calls"}]}`,
		"data: [DONE]")
	_, calls, failure := streamed(t, func() (<-chan StreamEvent, error) {
		return NewOpenAICompat(url, "").Chat(context.Background(), ChatRequest{Model: "m", Messages: hi()})
	})
	if failure != nil || len(calls) != 2 {
		t.Fatalf("%d calls, %v: %+v", len(calls), failure, calls)
	}
	if calls[0].ToolUseID != "call_a" || string(calls[0].ToolInput) != `{"path":"a.go"}` ||
		calls[1].ToolUseID != "call_b" || string(calls[1].ToolInput) != `{"pattern":"*.go"}` {
		t.Errorf("the calls: %+v", calls)
	}

	// Interleaved, each delta naming its call: the rest of call_a after
	// call_b began is still call_a's. (Found by review.)
	url = sseServer(t,
		`data: {"choices":[{"delta":{"tool_calls":[{"id":"call_a","type":"function","function":{"name":"read_file","arguments":"{\"path\":"}}]}}]}`,
		`data: {"choices":[{"delta":{"tool_calls":[{"id":"call_b","type":"function","function":{"name":"glob","arguments":"{\"pattern\":\"*.go\"}"}}]}}]}`,
		`data: {"choices":[{"delta":{"tool_calls":[{"id":"call_a","function":{"arguments":"\"a.go\"}"}}]},"finish_reason":"tool_calls"}]}`,
		"data: [DONE]")
	_, calls, failure = streamed(t, func() (<-chan StreamEvent, error) {
		return NewOpenAICompat(url, "").Chat(context.Background(), ChatRequest{Model: "m", Messages: hi()})
	})
	if failure != nil || len(calls) != 2 {
		t.Fatalf("interleaved: %d calls, %v: %+v", len(calls), failure, calls)
	}
	byID := map[string]string{}
	for _, c := range calls {
		byID[c.ToolUseID] = string(c.ToolInput)
	}
	if byID["call_a"] != `{"path":"a.go"}` || byID["call_b"] != `{"pattern":"*.go"}` {
		t.Errorf("interleaved, the calls: %+v", calls)
	}
}

// A refusal cut short for the canary report is cut on a character.
func TestARawRefusalIsCutOnACharacter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, "A"+strings.Repeat("가", 400))
	}))
	defer srv.Close()
	_, err := NewOpenAICompat(srv.URL, "").RawChat(context.Background(), []byte(`{}`))
	if err == nil || !utf8.ValidString(err.Error()) {
		t.Errorf("%q", err)
	}
}
