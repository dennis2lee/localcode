package agent

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"localcode/internal/config"
	"localcode/internal/provider"
)

// translatingProvider answers a translation request with the deltas it is
// given, and keeps the request.
type translatingProvider struct {
	mu     sync.Mutex
	req    provider.ChatRequest
	deltas []string
	stop   string
	err    error
}

func (p *translatingProvider) Chat(_ context.Context, req provider.ChatRequest) (<-chan provider.StreamEvent, error) {
	p.mu.Lock()
	p.req = req
	p.mu.Unlock()
	ch := make(chan provider.StreamEvent, len(p.deltas)+3)
	for _, d := range p.deltas {
		ch <- provider.StreamEvent{Type: provider.EventTextDelta, TextDelta: d}
	}
	if p.err != nil {
		ch <- provider.StreamEvent{Type: provider.EventError, Err: p.err}
	}
	if p.stop != "" {
		ch <- provider.StreamEvent{Type: provider.EventMessageStop, StopReason: p.stop}
	}
	close(ch)
	return ch, nil
}

func translateLoop(t *testing.T, p *translatingProvider) *Loop {
	t.Helper()
	loop := newSmartLoop(t, "http://127.0.0.1:1")
	loop.Providers = map[string]provider.Provider{"local": p}
	return loop
}

func TestATranslationIsOneCallIntoTheTargetLanguage(t *testing.T) {
	p := &translatingProvider{deltas: []string{"안녕", "하세요"}}
	loop := translateLoop(t, p)
	loop.Config.SetTranslateRuntime("", "Korean")
	var got []string
	var started TranslateResult
	res, err := loop.Translate(context.Background(), "  Hello  ", func(r TranslateResult) { started = r }, func(d string) { got = append(got, d) })
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "안녕하세요" || res.Target != "Korean" || res.Agent != "general-purpose" || res.Model != "claude-opus-5" || res.Cut {
		t.Fatalf("%+v", res)
	}
	if started.Agent != "general-purpose" || started.Model != "claude-opus-5" || started.Target != "Korean" || started.Text != "" {
		t.Errorf("told at the start %+v", started)
	}
	if strings.Join(got, "|") != "안녕|하세요" {
		t.Errorf("deltas %q", got)
	}
	req := p.req
	if len(req.Tools) != 0 {
		t.Errorf("offered tools: %v", req.Tools)
	}
	if !strings.Contains(req.System, "You translate text into Korean.") || !strings.Contains(req.System, "If the text is already in Korean, reply with it unchanged.") {
		t.Errorf("system prompt: %q", req.System)
	}
	if len(req.Messages) != 1 || req.Messages[0].Role != provider.RoleUser {
		t.Fatalf("messages %+v", req.Messages)
	}
	if body := req.Messages[0].Content[0].Text; body != "<text>\nHello\n</text>" {
		t.Errorf("the selection went as %q", body)
	}
	if req.MaxTokens != 1024 {
		t.Errorf("room %d, want the 1,024 floor for a short text", req.MaxTokens)
	}
}

func TestTheTranslateAgentsModelTranslates(t *testing.T) {
	p := &translatingProvider{deltas: []string{"x"}}
	loop := translateLoop(t, p)
	if loop.Config.Agents == nil {
		loop.Config.Agents = map[string]config.AgentConfig{}
	}
	loop.Config.Agents["cheap-translator"] = config.AgentConfig{Profile: "cheap"}
	loop.Config.SetTranslateRuntime("cheap-translator", "")
	res, err := loop.Translate(context.Background(), "y", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.req.Model != "claude-haiku-4-5" || res.Agent != "cheap-translator" || res.Target != config.DefaultTranslateTarget {
		t.Errorf("model %q, %+v", p.req.Model, res)
	}
	loop.Config.SetTranslateRuntime("no-such-agent", "Korean")
	if _, err := loop.Translate(context.Background(), "y", nil, nil); err == nil || !strings.Contains(err.Error(), "no-such-agent") {
		t.Errorf("an agent that is not one: %v", err)
	}
}

func TestATranslationTheModelCutShortOrFailedSaysSo(t *testing.T) {
	p := &translatingProvider{deltas: []string{"half"}, stop: "max_tokens"}
	loop := translateLoop(t, p)
	res, err := loop.Translate(context.Background(), "whole", nil, nil)
	if err != nil || !res.Cut || res.Text != "half" {
		t.Errorf("%+v %v", res, err)
	}
	p.stop, p.err = "", errors.New("the provider is down")
	if _, err := loop.Translate(context.Background(), "whole", nil, nil); err == nil || !strings.Contains(err.Error(), "the provider is down") {
		t.Errorf("%v", err)
	}
}

func TestNothingOrTooMuchIsRefusedBeforeAnyCall(t *testing.T) {
	p := &translatingProvider{deltas: []string{"x"}}
	loop := translateLoop(t, p)
	if _, err := loop.Translate(context.Background(), " \n\t", nil, nil); !errors.Is(err, ErrNothingToTranslate) {
		t.Errorf("blank: %v", err)
	}
	if _, err := loop.Translate(context.Background(), strings.Repeat("가", MaxTranslateRunes+1), nil, nil); err == nil {
		t.Error("an over-long selection was sent")
	}
	if p.req.Model != "" {
		t.Errorf("a refused selection reached the model: %+v", p.req)
	}
}

func TestTheRoomForATranslationFollowsItsLength(t *testing.T) {
	for _, c := range []struct {
		runes, ceiling, want int
	}{
		{10, 0, 1024},
		{1000, 0, 3256},
		{1000, 2000, 2000},
		{20000, 0, 32000},
	} {
		if got := translateMaxTokens(strings.Repeat("a", c.runes), c.ceiling); got != c.want {
			t.Errorf("%d runes, ceiling %d: %d, want %d", c.runes, c.ceiling, got, c.want)
		}
	}
}
