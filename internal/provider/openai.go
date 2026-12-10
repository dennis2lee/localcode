package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
)

// OpenAICompat talks to any OpenAI-compatible /v1/chat/completions endpoint
// (LM Studio, vLLM, etc.) and translates to/from the internal block model.
type OpenAICompat struct {
	BaseURL string
	APIKey  string
	// Headers go on every request this provider sends, from the
	// provider's "headers" in config.json. See newRequest.
	Headers map[string]string
	Client  *http.Client
}

func NewOpenAICompat(baseURL, apiKey string) *OpenAICompat {
	return &OpenAICompat{
		BaseURL: strings.TrimRight(baseURL, "/"),
		APIKey:  apiKey,
		Client:  debugClient(),
	}
}

// --- wire types (OpenAI chat/completions) ---

type oaMessage struct {
	Role         string          `json:"role"`
	Content      string          `json:"content"`
	MultiContent []oaContentPart `json:"-"`
	ToolCalls    []oaToolCall    `json:"tool_calls,omitempty"`
	ToolCallID   string          `json:"tool_call_id,omitempty"`
}

type oaContentPart struct {
	Type     string      `json:"type"`
	Text     string      `json:"text,omitempty"`
	ImageURL *oaImageURL `json:"image_url,omitempty"`
}

type oaImageURL struct {
	URL string `json:"url"`
}

// MarshalJSON writes "content" on every message, and null for an assistant
// turn that is only tool calls.
//
// The key used to be left out whenever the text was empty: every assistant
// turn that did nothing but call a tool, every tool result that came back
// empty, and every assistant turn that held only reasoning. The API allows
// the first. A LiteLLM proxy forwarding to a model in Anthropic's shape
// did not: it answered 400 with "AnthropicException - 'content'", the name
// of the missing key, and the session could not go on. Its tool-result
// conversion reads the key without checking that it is there. A
// conversation started on Bedrock and moved to such an endpoint carried
// dozens of these turns. llama.cpp refuses the last shape, an assistant
// turn with neither content nor tool_calls.
//
// Null for tool calls alone, because that is what OpenAI itself returns
// for such a turn, so every server that takes its own replies back takes
// it: LiteLLM, vLLM, llama.cpp and Ollama read null as no text. An empty
// string is not the same thing to all of them. LiteLLM rewrites "" in an
// assistant turn into a placeholder sentence before passing it to an
// Anthropic-shaped backend, which would put that sentence into every
// tool-calling turn of the history.
//
// "" everywhere else. Without tool calls, null is not a value the API
// allows, and Ollama refuses it ("invalid message content type"). The one
// assistant turn that gets "" is one that held only reasoning, which is
// rare, and LiteLLM gives it the placeholder sentence: Anthropic refuses
// an empty assistant turn, so something has to stand there.
func (m oaMessage) MarshalJSON() ([]byte, error) {
	var content any = m.Content
	switch {
	case len(m.MultiContent) > 0:
		content = m.MultiContent
	case m.Content == "" && len(m.ToolCalls) > 0:
		content = nil
	}
	return json.Marshal(struct {
		Role       string       `json:"role"`
		Content    any          `json:"content"`
		ToolCalls  []oaToolCall `json:"tool_calls,omitempty"`
		ToolCallID string       `json:"tool_call_id,omitempty"`
	}{m.Role, content, m.ToolCalls, m.ToolCallID})
}

type oaToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type oaTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Parameters  json.RawMessage `json:"parameters"`
	} `json:"function"`
}

type oaRequest struct {
	Model    string      `json:"model"`
	Messages []oaMessage `json:"messages"`
	Tools    []oaTool    `json:"tools,omitempty"`
	// ToolChoice is "none" when the request carries tools the model may
	// not call, and absent otherwise. Sent only alongside tools: the
	// field without them is a request OpenAI refuses.
	ToolChoice  string  `json:"tool_choice,omitempty"`
	Stream      bool    `json:"stream"`
	MaxTokens   int     `json:"max_tokens,omitempty"`
	Temperature float64 `json:"temperature,omitempty"`

	// TopP is in the OpenAI schema. TopK is not — it is a vLLM
	// extension, which is where it is wanted: muse's own recipe names
	// top_k 64 alongside temperature 1.0 and top_p 0.95. Both are sent
	// only when a profile asked, so a server that has never heard of
	// top_k only ever sees it from somebody who set it deliberately.
	TopP *float64 `json:"top_p,omitempty"`
	TopK *int     `json:"top_k,omitempty"`

	// StreamOptions requests a final usage-only chunk (empty "choices")
	// at the end of the stream — an OpenAI-compat server that doesn't
	// recognize this field just ignores it, so it's safe to always send.
	StreamOptions *oaStreamOptions `json:"stream_options,omitempty"`

	// ReasoningEffort is the OpenAI-compatible spelling of how hard to
	// think: "low", "medium", "high". Sent only when a profile asked for
	// one, which is what keeps this safe on a server that has never heard
	// of it — most ignore an unknown field, and the ones that refuse it
	// only ever see it from somebody who set it on purpose.
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
}

type oaStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

// streamErrorText is what an in-stream error says: its message, or the
// error itself when it is a string or has no message. "" when there is
// none.
func streamErrorText(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var obj struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &obj) == nil && obj.Message != "" {
		return obj.Message
	}
	return string(raw)
}

type oaStreamChunk struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
			// Reasoning, under both names it arrives with.
			//
			// Not in the OpenAI API and in most of what speaks its
			// protocol: DeepSeek introduced reasoning_content and vLLM,
			// SGLang, LM Studio, llama.cpp and Ollama followed it, while
			// OpenRouter and a few others send reasoning. A server sends
			// one or the other, never both, so reading both costs nothing
			// and is the difference between seeing a local model think
			// and watching it run tools in silence.
			//
			// It is displayed and never sent back: broadcast to the
			// clients as it streams, and toOpenAIMessages has no case for
			// a thinking block, which is what keeps a reply that reasoned
			// from growing a field on the way back in. A muse model's
			// block is also written to the session log whole, while
			// fold_thinking is on, for the clients to draw again (see
			// consumeStream); the model is never sent it.
			ReasoningContent string `json:"reasoning_content"`
			Reasoning        string `json:"reasoning"`
			ToolCalls        []struct {
				// A pointer, because some servers leave it out. See
				// callIndex.
				Index    *int   `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`

	// Error is a failure the server reports after the stream began,
	// which vLLM, LiteLLM and OpenAI itself send as a chunk of its own.
	Error json.RawMessage `json:"error"`

	// Usage arrives on its own final chunk with empty Choices, only when
	// the request set stream_options.include_usage.
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		// The part of prompt_tokens a prompt cache served, where the
		// server says: OpenAI does, and vLLM with prefix caching.
		PromptTokensDetails *struct {
			CachedTokens int `json:"cached_tokens"`
		} `json:"prompt_tokens_details,omitempty"`
		// The part of completion_tokens spent reasoning, where the
		// server says: OpenAI does, and vLLM and DeepSeek for their
		// reasoning models.
		CompletionTokensDetails *struct {
			ReasoningTokens int `json:"reasoning_tokens"`
		} `json:"completion_tokens_details,omitempty"`
	} `json:"usage,omitempty"`
}

// oaUsageEvent reports an OpenAI-compatible usage chunk the way the
// Anthropic and Bedrock adapters report theirs: InputTokens is what was
// counted fresh and CacheReadTokens what the prompt cache served, apart.
// prompt_tokens includes the cached part, so it is split here rather
// than reported whole, where /usage would have counted cached prompt as
// fresh input and the cache as nothing. The whole prompt is the sum of
// the two either way, which is all the context window reads.
func oaUsageEvent(prompt, completion int, details *struct {
	CachedTokens int `json:"cached_tokens"`
}) StreamEvent {
	cached := 0
	if details != nil && details.CachedTokens > 0 {
		cached = min(details.CachedTokens, prompt)
	}
	return StreamEvent{Type: EventUsage, InputTokens: prompt - cached, OutputTokens: completion, CacheReadTokens: cached}
}

// withReasoning adds to a usage event the part of its output the server
// says was reasoning, held to the output it is part of.
func withReasoning(ev StreamEvent, details *struct {
	ReasoningTokens int `json:"reasoning_tokens"`
}) StreamEvent {
	if details != nil && details.ReasoningTokens > 0 {
		ev.ReasoningTokens = min(details.ReasoningTokens, ev.OutputTokens)
	}
	return ev
}

// toOpenAIMessages translates our block-based messages (plus system prompt)
// into the OpenAI role/content/tool_calls shape. Anthropic-style tool_result
// blocks (carried inside a "user" message) become separate role:"tool"
// messages, since OpenAI has no equivalent block-in-message concept.
func toOpenAIMessages(system string, msgs []Message) []oaMessage {
	var out []oaMessage
	if system != "" {
		out = append(out, oaMessage{Role: "system", Content: system})
	}

	for _, m := range msgs {
		switch m.Role {
		case RoleUser:
			hasImage := false
			for _, b := range m.Content {
				if b.Type == BlockImage {
					hasImage = true
					break
				}
			}
			if !hasImage {
				var text strings.Builder
				for _, b := range m.Content {
					switch b.Type {
					case BlockText:
						writeTextBlock(&text, b.Text)
					case BlockToolResult:
						out = append(out, oaMessage{
							Role:       "tool",
							Content:    b.ToolResultContent,
							ToolCallID: b.ToolUseID,
						})
					}
				}
				if text.Len() > 0 {
					out = append(out, oaMessage{Role: "user", Content: text.String()})
				}
			} else {
				var parts []oaContentPart
				var text strings.Builder
				for _, b := range m.Content {
					switch b.Type {
					case BlockText:
						if b.Text != "" {
							writeTextBlock(&text, b.Text)
							parts = append(parts, oaContentPart{
								Type: "text",
								Text: b.Text,
							})
						}
					case BlockImage:
						dataURI := fmt.Sprintf("data:%s;base64,%s", b.MediaType, base64.StdEncoding.EncodeToString(b.Data))
						parts = append(parts, oaContentPart{
							Type: "image_url",
							ImageURL: &oaImageURL{
								URL: dataURI,
							},
						})
					case BlockToolResult:
						out = append(out, oaMessage{
							Role:       "tool",
							Content:    b.ToolResultContent,
							ToolCallID: b.ToolUseID,
						})
					}
				}
				if len(parts) > 0 {
					out = append(out, oaMessage{
						Role:         "user",
						Content:      text.String(),
						MultiContent: parts,
					})
				}
			}

		case RoleAssistant:
			var text strings.Builder
			var calls []oaToolCall
			for _, b := range m.Content {
				switch b.Type {
				case BlockText:
					writeTextBlock(&text, b.Text)
				case BlockToolUse:
					tc := oaToolCall{ID: b.ToolUseID, Type: "function"}
					tc.Function.Name = b.ToolName
					// "{}" for no input, and for input that is not a
					// JSON object, as the Anthropic and Bedrock encoders
					// send it. arguments is a JSON string that Ollama and
					// LiteLLM both parse: "" is not JSON, and a model's
					// broken arguments sent back were refused with every
					// request after them. See SendableToolInput.
					tc.Function.Arguments = string(SendableToolInput(b.ToolInput))
					calls = append(calls, tc)
				}
			}
			out = append(out, oaMessage{Role: "assistant", Content: text.String(), ToolCalls: calls})
		}
	}
	return out
}

// writeTextBlock appends one text block to a message being flattened into
// the single string this wire format has for the several blocks a message
// may hold.
//
// Separated by a blank line, because two blocks are two things that were
// said and this used to join them with nothing at all. The shape that
// exposed it is the one every compaction leaves: the summary replaces the
// history as one user message, so the next prompt is a second user
// message, sendableHistory merges them to keep the alternation the other
// providers require, and the person's question arrived spliced onto the
// end of a sentence about something else — "...they discussed three
// files.fourth question, after the compaction". Anthropic and Bedrock
// were never affected, because both keep the blocks apart on the wire;
// this is the one adapter that has to choose, and it was choosing badly.
//
// A single block is untouched, which is every ordinary turn: nothing is
// written before the first non-empty block, and an empty one is not a
// paragraph anybody wrote.
func writeTextBlock(b *strings.Builder, text string) {
	if text == "" {
		return
	}
	if b.Len() > 0 {
		b.WriteString("\n\n")
	}
	b.WriteString(text)
}

// openAIEffort is the value for "reasoning_effort", or "" for a request
// that should not carry the field at all.
func openAIEffort(e Effort) string {
	switch e {
	case EffortLow, EffortMedium, EffortHigh:
		return string(e)
	case EffortXHigh:
		// The field's vocabulary stops at high. The level still reaches
		// the models that have a word for it, muse among them, through
		// their system prompt: see museReasoningLine in internal/agent.
		return string(EffortHigh)
	}
	return ""
}

func toOpenAITools(tools []Tool) []oaTool {
	out := make([]oaTool, 0, len(tools))
	for _, t := range tools {
		var ot oaTool
		ot.Type = "function"
		ot.Function.Name = t.Name
		ot.Function.Description = t.Description
		ot.Function.Parameters = t.InputSchema
		out = append(out, ot)
	}
	return out
}

func mapFinishReason(r string) string {
	switch r {
	case "tool_calls":
		return "tool_use"
	case "length":
		return "max_tokens"
	default:
		return "end_turn"
	}
}

func (p *OpenAICompat) Chat(ctx context.Context, req ChatRequest) (<-chan StreamEvent, error) {
	if err := ValidateRequestImages(req); err != nil {
		return nil, err
	}
	body := oaRequest{
		Model:         req.Model,
		Messages:      toOpenAIMessages(req.System, req.Messages),
		Tools:         toOpenAITools(req.Tools),
		Stream:        true,
		MaxTokens:     req.MaxTokens,
		Temperature:   req.Temperature,
		TopP:          req.TopP,
		TopK:          req.TopK,
		StreamOptions: &oaStreamOptions{IncludeUsage: true},
		// "off" is not sent as a level. The field's own vocabulary is
		// low/medium/high, servers disagree about whether there is a word
		// for "none", and asking for something no server agrees on is a
		// worse answer than saying nothing — which is what a model's own
		// default already is.
		ReasoningEffort: openAIEffort(req.Effort),
	}
	if req.ToolChoice != "" && len(body.Tools) > 0 {
		body.ToolChoice = req.ToolChoice
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := newRequest(ctx, http.MethodPost, p.BaseURL+"/chat/completions", bytes.NewReader(payload), p.Headers)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if p.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.APIKey)
	}

	resp, err := clientOr(p.Client).Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		// Without what it was sent: an endpoint's refusal can quote the
		// key, and the error is shown and kept in the conversation's log,
		// which is pasted into chats and issues. (Found by review.)
		body := p.RedactSecrets(errorBody(resp.Body))
		return nil, wrapVisionRefusal(fmt.Errorf("openai-compat endpoint returned %d: %s%s",
			resp.StatusCode, body, p.refusalHint(resp.StatusCode, body)), req.Model)
	}

	out := make(chan StreamEvent, 16)

	go func() {
		defer resp.Body.Close()
		defer close(out)

		// Track partial tool_call argument accumulation per stream index,
		// since providers send tool_calls incrementally across chunks.
		// name is a builder, not a string, for the same reason args is:
		// the OpenAI streaming shape lets a function name arrive across
		// deltas for one index, and several local servers do exactly
		// that. Assigning the last fragment — or, as this did, keeping
		// the first — silently renames the tool, and the name is what
		// picks which tool runs. "read_file" split in two arrived as
		// "read_", which the registry then reported as a tool that does
		// not exist.
		type pending struct {
			id      string
			name    strings.Builder
			args    strings.Builder
			started bool
		}
		calls := map[int]*pending{}
		flushed := false
		// Whether reasoning is currently open, so it can be closed once.
		reasoned := false
		// Reasoning a server put at the start of the answer, as
		// <think>…</think>, split off it. See inlineThink.
		inline := &inlineThink{}
		// fieldReasoned is whether this reply has carried reasoning in its
		// own field. A server that does that and also leaves the block in
		// the content (llama.cpp's deepseek-legacy format) sends the same
		// reasoning twice, and the inline copy is dropped rather than
		// shown a second time.
		fieldReasoned := false
		emitReasoning := func(s string) bool {
			if s == "" {
				return true
			}
			reasoned = true
			select {
			case out <- StreamEvent{Type: EventThinkingDelta, ThinkingDelta: s}:
				return true
			case <-ctx.Done():
				return false
			}
		}
		emitText := func(s string) bool {
			if s == "" {
				return true
			}
			select {
			case out <- StreamEvent{Type: EventTextDelta, TextDelta: s}:
				return true
			case <-ctx.Done():
				return false
			}
		}

		// endReasoning closes the reasoning block. No text travels with
		// it: the deltas were the whole of it, and the block a thinking
		// end produces is dropped by toOpenAIMessages rather than sent
		// back, which is what makes carrying the text here pointless and
		// carrying a signature impossible — this protocol has none.
		endReasoning := func() bool {
			select {
			case out <- StreamEvent{Type: EventThinkingEnd}:
				return true
			case <-ctx.Done():
				return false
			}
		}

		// callID is the id this tool call will be answered under.
		//
		// The real API always sends one, and several local servers do not:
		// they stream a tool call with a name, arguments, and no id at all.
		// An empty id travels all the way back as a tool_result nothing can
		// be matched to, so one is made up here — the only requirement is
		// that it is stable within the reply, which the stream index is.
		callID := func(index int, p *pending) string {
			if p.id == "" {
				p.id = fmt.Sprintf("call_%d", index)
			}
			return p.id
		}

		// callIndex is the call a delta belongs to: its index, or, from a
		// server that leaves the index out, a new call for an id not seen
		// on the call before, and that call for a delta without an id.
		// Every call such a server sent was read as call 0, so two calls
		// became one, with both names and both arguments run together.
		// (Found by review.)
		lastIndex := -1
		callIndex := func(given *int, id string) int {
			if given != nil {
				lastIndex = *given
				return lastIndex
			}
			// An id seen before is that call, whatever came between: a
			// server that interleaves two calls' deltas. (Found by review.)
			if id != "" {
				for i, c := range calls {
					if c != nil && c.id == id {
						lastIndex = i
						return lastIndex
					}
				}
			}
			if lastIndex < 0 || (id != "" && calls[lastIndex] != nil && calls[lastIndex].id != "" && calls[lastIndex].id != id) {
				next := 0
				for i := range calls {
					next = max(next, i+1)
				}
				lastIndex = next
			}
			return lastIndex
		}

		// startCall announces a tool call once, with its whole name.
		//
		// Deferred until the name can be known to be complete, which in
		// this format is when the arguments begin: a name and its
		// arguments are separate fields, and no server sends the second
		// before finishing the first. A call that never carries arguments
		// is announced at the flush instead, so every End still has a
		// Start to pair with.
		startCall := func(index int, p *pending) bool {
			if p.started {
				return true
			}
			p.started = true
			select {
			case out <- StreamEvent{Type: EventToolUseStart, ToolUseID: callID(index, p), ToolName: p.name.String()}:
				return true
			case <-ctx.Done():
				return false
			}
		}

		// flushCalls closes out every tool call the reply asked for, in the
		// index order the model issued them — tools are executed in the
		// order these arrive, and the model's own ordering is usually the
		// point (read a file, then edit what was read).
		//
		// Called both when a finish_reason arrives and, failing that, when
		// the stream simply ends. The second case is not hypothetical: a
		// local server that closes after [DONE] without ever sending a
		// finish_reason left every tool call it had just streamed sitting in
		// this map, so the turn ended with the model having asked to run
		// something and nothing having run. That is what "it stops
		// mid-task, and one more prompt carries on" looked like.
		flushCalls := func() bool {
			if flushed {
				return false
			}
			flushed = true
			indexes := make([]int, 0, len(calls))
			for i := range calls {
				indexes = append(indexes, i)
			}
			sort.Ints(indexes)
			for _, i := range indexes {
				p := calls[i]
				if !startCall(i, p) {
					return false
				}
				select {
				case out <- StreamEvent{Type: EventToolUseEnd, ToolUseID: callID(i, p), ToolInput: json.RawMessage(p.args.String())}:
				case <-ctx.Done():
					return false
				}
			}
			return len(calls) > 0
		}

		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

		emitErr := func(err error) {
			select {
			case out <- StreamEvent{Type: EventError, Err: wrapVisionRefusal(err, req.Model)}:
			case <-ctx.Done():
			}
		}

		for scanner.Scan() {
			data, ok := sseData(scanner.Text())
			if !ok {
				continue
			}
			if data == "[DONE]" {
				break
			}

			var chunk oaStreamChunk
			if err := json.Unmarshal([]byte(data), &chunk); err != nil {
				continue // ignore malformed keep-alive/comment lines
			}
			// Read as the failure it is. Skipped as a chunk with no
			// choices, the stream then ended with nothing said and no
			// error, so the turn ended empty and nothing was retried or
			// reported. (Found by review.)
			if msg := streamErrorText(chunk.Error); msg != "" {
				emitErr(fmt.Errorf("openai-compat stream error: %s", p.RedactSecrets(msg)))
				return
			}
			// Usage first, and outside the no-choices branch: the OpenAI
			// API sends it on a final chunk of its own, but vLLM and
			// several compatible proxies attach it to a chunk that still
			// carries a choice. Reading it only when there were no
			// choices dropped their token counts silently, which shows up
			// as a context meter that never moves.
			if chunk.Usage != nil {
				select {
				case out <- withReasoning(oaUsageEvent(chunk.Usage.PromptTokens, chunk.Usage.CompletionTokens, chunk.Usage.PromptTokensDetails), chunk.Usage.CompletionTokensDetails):
				case <-ctx.Done():
					return
				}
			}
			if len(chunk.Choices) == 0 {
				continue
			}
			choice := chunk.Choices[0]

			if reasoning := choice.Delta.ReasoningContent + choice.Delta.Reasoning; reasoning != "" {
				fieldReasoned = true
				if !emitReasoning(reasoning) {
					return
				}
			}

			// The answer's text, less any reasoning at its start.
			var text string
			if choice.Delta.Content != "" {
				var inlineReasoning string
				inlineReasoning, text = inline.feed(choice.Delta.Content)
				if fieldReasoned {
					inlineReasoning = ""
				}
				if !emitReasoning(inlineReasoning) {
					return
				}
			}
			// A tool call ends reasoning the model never closed.
			if len(choice.Delta.ToolCalls) > 0 && inline.inside() {
				r, t := inline.flush()
				if fieldReasoned {
					r = ""
				}
				if !emitReasoning(r) {
					return
				}
				text += t
			}

			// The reasoning is over the moment anything else arrives.
			//
			// There is no end-of-reasoning marker in this protocol — the
			// field simply stops appearing — so the first content or tool
			// call is the signal. Closing it matters to the clients: the
			// TUI's status line says "thinking" until it is told
			// otherwise, and the Web UI leaves the block open.
			if reasoned && (text != "" || len(choice.Delta.ToolCalls) > 0) {
				reasoned = false
				if !endReasoning() {
					return
				}
			}

			if !emitText(text) {
				return
			}

			for _, tc := range choice.Delta.ToolCalls {
				index := callIndex(tc.Index, tc.ID)
				p, ok := calls[index]
				if !ok {
					p = &pending{}
					calls[index] = p
				}
				if tc.ID != "" {
					p.id = tc.ID
				}
				if tc.Function.Name != "" {
					p.name.WriteString(tc.Function.Name)
				}
				if tc.Function.Arguments != "" {
					if !startCall(index, p) {
						return
					}
					p.args.WriteString(tc.Function.Arguments)
					select {
					case out <- StreamEvent{Type: EventToolUseInputDelta, ToolUseID: callID(index, p), InputDelta: tc.Function.Arguments}:
					case <-ctx.Done():
						return
					}
				}
			}

			if choice.FinishReason != "" {
				// What the inline split was still holding is placed now:
				// the end of a reasoning block never closed, or a start
				// that never became a tag.
				r, t := inline.flush()
				if fieldReasoned {
					r = ""
				}
				if !emitReasoning(r) {
					return
				}
				// A reply that reasoned and then stopped without saying
				// anything closes here. Rare, and the cost of missing it
				// is a status line stuck on "thinking" for the rest of
				// the session.
				if reasoned {
					reasoned = false
					if !endReasoning() {
						return
					}
				}
				if !emitText(t) {
					return
				}
				hadCalls := flushCalls()
				// A reply that asked for tools asked for tools, whatever
				// the server called the reason it stopped. "stop"
				// alongside tool_calls is common on local servers, and
				// taking it at its word ended the turn with the calls
				// never run.
				reason := mapFinishReason(choice.FinishReason)
				if hadCalls && reason == "end_turn" {
					reason = "tool_use"
				}
				select {
				case out <- StreamEvent{Type: EventMessageStop, StopReason: reason}:
				case <-ctx.Done():
					return
				}
			}
		}
		if err := readError(ctx, scanner.Err()); err != nil {
			emitErr(fmt.Errorf("read stream: %w", err))
			return
		}
		// And the same for a stream that simply ended.
		r, t := inline.flush()
		if fieldReasoned {
			r = ""
		}
		if !emitReasoning(r) {
			return
		}
		if reasoned {
			reasoned = false
			if !endReasoning() {
				return
			}
		}
		if !emitText(t) {
			return
		}
		// The stream ended without a finish_reason ever arriving. Whatever
		// the server meant by that, the tool calls it streamed are still
		// the ones the model asked for.
		if flushCalls() {
			select {
			case out <- StreamEvent{Type: EventMessageStop, StopReason: "tool_use"}:
			case <-ctx.Done():
			}
		}
	}()

	return out, nil
}
