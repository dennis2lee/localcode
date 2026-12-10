// Package provider abstracts over model backends (Bedrock, OpenAI-compatible
// local/remote endpoints) behind a single interface. The internal message
// format is the Anthropic content-block model (text / tool_use / tool_result
// / thinking) because it is the more expressive of the two on the wire —
// OpenAI-compat adapters translate into and out of it, not the other way
// around.
package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

type Message struct {
	Role    Role    `json:"role"`
	Content []Block `json:"content"`
}

// Block is a tagged union over content block kinds. Exactly one of the
// typed fields is set, selected by Type.
type Block struct {
	Type BlockType `json:"type"`

	Text string `json:"text,omitempty"` // BlockText, BlockThinking

	// Signature is the provider's attestation of a thinking block, and it
	// travels with the text because the text is worthless without it: an
	// API that produced reasoning refuses a continuation whose thinking
	// block is not the one it signed. Empty for every other block kind.
	Signature string `json:"signature,omitempty"` // BlockThinking

	ToolUseID string          `json:"tool_use_id,omitempty"` // BlockToolUse, BlockToolResult
	ToolName  string          `json:"tool_name,omitempty"`   // BlockToolUse
	ToolInput json.RawMessage `json:"tool_input,omitempty"`  // BlockToolUse

	ToolResultContent string `json:"tool_result_content,omitempty"` // BlockToolResult

	// MediaType and Data carry one image. An image is bytes plus the
	// type that says how to read them, and neither is worth anything
	// without the other, so they travel together the way a thinking
	// block's text travels with its signature. Raw bytes rather than
	// base64 text: two of the three adapters want base64 on the wire and
	// one wants the bytes, so the decoded form is the one all three can
	// reach without a round trip, and the session log encodes them once
	// on its own terms.
	MediaType string `json:"media_type,omitempty"` // BlockImage
	Data      []byte `json:"data,omitempty"`       // BlockImage
	IsError   bool   `json:"is_error,omitempty"`   // BlockToolResult

	// Source is the prompt-entry ID for a block whose author the message
	// role does not express: a skill body or a command expansion sent as
	// the user's turn, a runtime notice localcode wrote into a user-role
	// message. Wire formats do not carry it, exactly as SystemBlock.Asset
	// is not carried; it is how the assembly manifest can name every
	// source in the request rather than only the ones created during the
	// call that happens to be running.
	//
	// Tool results need no Source: their author is derivable from the
	// tool_use block they answer, which is in the same history. The one
	// exception is a result carrying material somebody else wrote,
	// which Sources names, because no pairing can recover it.
	Source  string        `json:"source,omitempty"`
	Sources []BlockSource `json:"sources,omitempty"`
}

// BlockSource is one contributor's material inside a block's text: the
// prompt-entry ID it belongs to, and the span of the text it occupies.
// Wire formats do not carry it, exactly as Source is not carried.
type BlockSource struct {
	ID   string `json:"id"`
	From int    `json:"from"`
	To   int    `json:"to"`
}

type BlockType string

const (
	BlockText       BlockType = "text"
	BlockThinking   BlockType = "thinking"
	BlockToolUse    BlockType = "tool_use"
	BlockToolResult BlockType = "tool_result"
	BlockImage      BlockType = "image"
)

func TextBlock(text string) Block { return Block{Type: BlockText, Text: text} }

func ToolResultBlock(toolUseID, content string, isError bool) Block {
	return Block{Type: BlockToolResult, ToolUseID: toolUseID, ToolResultContent: content, IsError: isError}
}

// Tool describes a callable tool in JSON Schema form, provider-agnostic.
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"input_schema"`
}

// SystemBlock is one source-distinct piece of the system prompt: the
// rendering of one prompt asset, still knowing which one.
//
// It exists so the distinction between sources survives to the adapter
// instead of dying in a fold. The Anthropic API takes system as an array
// of blocks and Bedrock takes a list of SystemContentBlocks, so on those
// backends the request on the wire keeps the same seams the assembly
// had; an adapter whose protocol takes one string folds at the last
// possible moment, and that fold is recorded as a lowering in the
// assembly manifest rather than happening invisibly here.
type SystemBlock struct {
	Text string
	// Asset is the prompt-asset ID this block rendered from. Wire
	// formats do not carry it; the manifest is where it joins the
	// request, and this field is what keeps adapter tests able to say
	// which block was which.
	Asset string
}

type ChatRequest struct {
	Model string
	// System is the folded system prompt: every block joined in order.
	// The compatibility form, and also what sizing arithmetic measures.
	System string
	// SystemBlocks is the same content with its seams intact, one block
	// per prompt asset in assembly order. When non-empty, an adapter
	// with a native multi-block system field sends these as separate
	// blocks; an adapter without one uses System and the fold is on the
	// record. Invariant: System equals the blocks joined with blank
	// lines, so the two forms cannot disagree about content.
	SystemBlocks []SystemBlock
	Messages     []Message
	Tools        []Tool
	MaxTokens    int
	Temperature  float64

	// TopP and TopK are the rest of the sampling family, nil when the
	// profile did not ask. See config.Profile for what each reaches on
	// which backend, and why they are pointers.
	TopP *float64
	TopK *int

	// CachePrefix asks the backend to mark prompt-cache breakpoints,
	// where it has them to mark. Two go at the end of the stable part —
	// the tool schemas and the system prompt, byte-identical from turn
	// to turn and the largest fixed cost in an agent request — and up to
	// two more move with the conversation, on the last blocks of the
	// last two messages. The history is append-only, so each request
	// reads the previous one's marked prefix at the cache rate and
	// writes only its own new suffix at the premium.
	//
	// A request rather than a guarantee. Providers ignore a breakpoint on
	// a prefix shorter than their minimum (1024 tokens on most Claude
	// models), a local OpenAI-compatible server does its own prefix
	// caching with nothing to declare, and Bedrock only honours it on
	// some models. Nothing fails when it is not honoured; the request is
	// simply priced as it was before.
	CachePrefix bool

	// Effort asks the model to spend more or less of its own reasoning on
	// this request. Empty says nothing at all, which is the default and
	// leaves every provider's request byte-identical to what it was.
	//
	// One word here, several wires under it: an OpenAI-compatible server
	// takes "reasoning_effort", and Anthropic's API takes a thinking
	// block whose shape depends on the model's age. What a level means is
	// therefore per provider and, on one of them, per model family — see
	// each adapter. localcode's part is to carry the intent, not to
	// pretend the wires agree.
	Effort Effort

	// ToolChoice constrains what the model may do with the tools on the
	// request. Empty is the default and puts nothing on the wire.
	//
	// ToolChoiceNone keeps the tool definitions in the request — so a
	// server's prefix cache still holds, which on a local model is the
	// difference between a one-second answer and a re-read of the whole
	// conversation — while telling the model it may not call one. It
	// exists for the one request keep_going makes (see
	// internal/agent/keep_going.go). Best effort: an adapter with no wire
	// for it sends nothing, and the caller treats a reply that calls a
	// tool anyway as the model's own decision to carry on.
	ToolChoice string
}

// ToolChoiceNone is the one ToolChoice value: the tools stay defined
// and the model may not call any of them.
const ToolChoiceNone = "none"

// Effort is how hard the model is asked to think. Off is not the same as
// unset: unset says nothing and leaves the model's own default alone,
// while off asks for the least the wire can express.
type Effort string

const (
	EffortUnset  Effort = ""
	EffortOff    Effort = "off"
	EffortLow    Effort = "low"
	EffortMedium Effort = "medium"
	EffortHigh   Effort = "high"
	// EffortXHigh is one step past high, and only some models have that
	// step. Muse reads "Reasoning strength: xhigh" from its system prompt
	// and its publisher asks for it on coding work. On the OpenAI wire it
	// is sent as high, the top of that vocabulary; on Anthropic's it is
	// the high budget, or adaptive where the model decides for itself.
	EffortXHigh Effort = "xhigh"
)

// Levels is every effort a person may configure, in order, for a message
// that has to list them.
func Levels() []Effort {
	return []Effort{EffortOff, EffortLow, EffortMedium, EffortHigh, EffortXHigh}
}

// ValidEffort reports whether s names a level. The empty string does not:
// callers that mean "unset" have it already and do not need to ask.
func ValidEffort(s string) bool {
	for _, e := range Levels() {
		if string(e) == s {
			return true
		}
	}
	return false
}

// StreamEvent is one item from a streamed model response. Exactly one field
// is meaningful per Type.
// readError is what a stream's read failing means once the stream has
// ended: the error, or nothing when the turn was cancelled.
//
// A cancelled turn closes the connection, the read fails with the
// cancel, and the readers offered that as a stream error. Their send
// selects between the event channel and the context's done channel,
// both ready by then, so about a third of cancels arrived as errors:
// the reply was closed as failed, an error line was drawn, and the reply
// the other two thirds kept was dropped. Pressing Esc had a coin flip's
// outcome.
func readError(ctx context.Context, err error) error {
	if err == nil || ctx.Err() != nil {
		return nil
	}
	return err
}

type StreamEvent struct {
	Type StreamEventType

	TextDelta string // EventTextDelta

	// ThinkingDelta is reasoning the model is doing rather than the
	// answer it is giving. Separate from TextDelta because it is not the
	// reply: appending it to the answer would put the model's working
	// where its conclusion goes.
	ThinkingDelta string // EventThinkingDelta
	// Signature arrives at the end of a thinking block. See Block.
	Signature string // EventThinkingEnd

	ToolUseID  string          // EventToolUseStart, EventToolUseInputDelta, EventToolUseEnd
	ToolName   string          // EventToolUseStart
	InputDelta string          // EventToolUseInputDelta (partial JSON fragment)
	ToolInput  json.RawMessage // EventToolUseEnd (full accumulated input)

	StopReason string // EventMessageStop: "end_turn" | "tool_use" | "max_tokens"

	InputTokens  int // EventUsage: size of this request's system+history+tools
	OutputTokens int // EventUsage: tokens generated so far this response
	// Cache accounting, where the provider reports it. Read tokens were
	// served from a previous request's cached prefix and are billed at a
	// fraction of the input rate; write tokens were put into the cache by
	// this request and are billed at a premium. Both are zero on a
	// provider that says nothing, which is not the same as "no caching
	// happened" and is why they are reported separately from InputTokens
	// rather than folded into it.
	CacheReadTokens  int // EventUsage
	CacheWriteTokens int // EventUsage
	// ReasoningTokens is the part of OutputTokens the model spent on
	// reasoning, where the server says (completion_tokens_details on an
	// OpenAI-compatible server). Zero where it does not, which is not the
	// same as "no reasoning".
	ReasoningTokens int // EventUsage

	Err error // EventError
}

type StreamEventType string

const (
	EventTextDelta StreamEventType = "text_delta"
	// EventThinkingDelta and EventThinkingEnd bracket one block of the
	// model's reasoning. The end carries the signature, which has to go
	// back with the block on the next request of the same turn.
	EventThinkingDelta     StreamEventType = "thinking_delta"
	EventThinkingEnd       StreamEventType = "thinking_end"
	EventToolUseStart      StreamEventType = "tool_use_start"
	EventToolUseInputDelta StreamEventType = "tool_use_input_delta"
	EventToolUseEnd        StreamEventType = "tool_use_end"
	EventMessageStop       StreamEventType = "message_stop"
	// EventUsage reports token usage for the in-progress response. A
	// provider may emit it multiple times (e.g. once early with just
	// InputTokens known, again at the end with final OutputTokens) —
	// consumers should treat each occurrence as the latest known totals,
	// not something to sum across events.
	EventUsage StreamEventType = "usage"
	EventError StreamEventType = "error"
)

// Provider is the single seam every model backend implements. Chat streams
// events on the returned channel until the response completes (a
// message_stop or error event) and then closes it.
type Provider interface {
	Chat(ctx context.Context, req ChatRequest) (<-chan StreamEvent, error)
}

// ImageBlock is one image in a message, for a caller that has the bytes
// and the media type and should not have to know the field names.
func ImageBlock(mediaType string, data []byte) Block {
	return Block{Type: BlockImage, MediaType: mediaType, Data: data}
}

// ImageBytes is the block's image data, empty for every other kind.
func (b Block) ImageBytes() []byte { return b.Data }

// MaxImageBytesPerMessage caps the images in one message, added together
// rather than counted one at a time: three images under the limit are
// still one request, and it is the request a model has to accept.
const MaxImageBytesPerMessage = 10 * 1024 * 1024

// MaxImagesPerRequest caps the images one request carries, over the whole
// history. Bedrock's Converse API takes 20 images in a request, and the
// Anthropic API takes none over 2000 pixels on a side once there are more
// than 20, so 20 keeps every image within both.
const MaxImagesPerRequest = 20

// SupportedImageMediaType reports whether all three adapters can carry
// this type. A function of the media type alone, so the table below is a
// table and not three fixtures.
//
// The intersection, not the union: an image localcode accepts has to be
// sendable wherever the conversation goes next, and a model switch
// mid-conversation must not turn history into something its own provider
// cannot express.
func SupportedImageMediaType(mediaType string) bool {
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return true
	}
	return false
}

// ValidateMessageImages refuses a message whose images cannot be sent:
// a type no adapter carries, or more bytes than one message may hold.
func ValidateMessageImages(m Message) error {
	var total int
	for _, b := range m.Content {
		if b.Type != BlockImage {
			continue
		}
		if !SupportedImageMediaType(b.MediaType) {
			return fmt.Errorf("unsupported image media type %q: only PNG, JPEG, GIF, and WEBP are supported", b.MediaType)
		}
		total += len(b.Data)
	}
	if total > MaxImageBytesPerMessage {
		return fmt.Errorf("images in one message total %d bytes, over the 10MB limit (%d bytes)",
			total, MaxImageBytesPerMessage)
	}
	return nil
}

// ValidateRequestImages checks every message before any adapter builds a
// wire form, so the refusal names the limit rather than arriving as a
// provider's own complaint about a body it could not parse.
func ValidateRequestImages(req ChatRequest) error {
	for _, m := range req.Messages {
		if err := ValidateMessageImages(m); err != nil {
			return err
		}
	}
	return nil
}

// visionRefusalPhrases are fragments an endpoint uses when it will not
// take an image. Quoted from what the three backends actually answer
// rather than remembered: an OpenAI-compatible server without vision
// answers 400 naming the content type it did not expect, Anthropic names
// the block type, and Bedrock's validation names the field.
var visionRefusalPhrases = []string{
	"image", "vision", "multimodal", "image_url", "content type",
	// A local server without vision often never says "image" at all: it
	// rejects the shape instead, because a text-only endpoint declares
	// content as a string and an image turns it into an array of blocks.
	// That complaint is the refusal, in the only words such a server has.
	"expected a string", "must be a string", "should be a string", "array of objects",
}

// notVisionRefusal are the failures that can carry an image-shaped word
// and mean something else entirely. Checked first, because a rate limit
// on a request that happened to carry an image is a rate limit.
var notVisionRefusal = []string{
	"rate limit", "rate_limit", "too many requests", "throttling",
	"context length", "context_length", "context window", "maximum context",
	"token limit exceeded",
	"canceled", "cancelled", "deadline exceeded",
	"unauthorized", "access denied", "accessdenied", "expired token",
	"credentials",
	// An image the model would take, but not at this size: "image
	// exceeds 5 MB maximum", "image dimensions exceed max allowed size",
	// a request over the server's byte limit. Telling the person the
	// model has no vision would have them switch it off on a model that
	// has it.
	"exceed", "too large", "too big", "request_too_large", "many-image",
	// The same, in Bedrock's validation words: "Value at
	// '...image.source.bytes' failed to satisfy constraint: Member must
	// have length less than or equal to 3932160", "Maximum number of
	// images per request is 20".
	"must have length", "less than or equal", "maximum number",
	// A server that is down, busy, still loading the model, or has no
	// such model. Its message often names the model, and a model whose
	// name says "vision" read as refusing images: kept from them for an
	// hour by a 503. Not every 5xx: llama.cpp refuses an image with a
	// 500 ("image input is not supported"), and its words are the
	// refusal. Nor every 404: OpenRouter answers an image no endpoint
	// can take with one ("No endpoints found that support image input").
	"not found", "notfound", "does not exist",
	"is loading", "currently loading", "unavailable", "overloaded",
	"internal server error", "bad gateway", "gateway timeout",
}

// IsVisionRefusal reports whether err means model would not take an
// image, for a caller outside this package that has to act on it. See
// isVisionRefusal.
func IsVisionRefusal(err error, model string) bool { return isVisionRefusal(err, model) }

// isVisionRefusal reports whether err means the model would not take an
// image. A function of the error alone -- no network, no model -- so a
// test drives it with any error value.
//
// Which models have vision is not knowable from here: a list is wrong the
// day a new model ships, and what a Bedrock account allows is not in the
// SDK or this repository. So localcode sends the image and reads the
// refusal, the way reasoningRejected reads a rejected thinking parameter
// rather than predicting which accounts accept one.
//
// The model's own name is taken out of the message first: a server echoes
// it, and "Llama-3.2-11B-Vision-Instruct" is not a refusal however its
// request failed.
func isVisionRefusal(err error, model string) bool {
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	if m := strings.ToLower(strings.TrimSpace(model)); m != "" {
		names := []string{m}
		if i := strings.LastIndex(m, "/"); i >= 0 {
			names = append(names, m[i+1:])
		}
		for _, name := range names {
			// Not a name that is itself one of the refusal's words: a
			// model aliased "vision" or "acme/image" would take "does not
			// support vision" with it.
			if !isRefusalPhrase(name) {
				lower = withoutName(lower, name)
			}
		}
	}
	for _, p := range notVisionRefusal {
		if strings.Contains(lower, p) {
			return false
		}
	}
	// vLLM's per-prompt image limit: "At most 1 image(s) may be provided
	// in one prompt." A model that takes one image takes images; at most
	// 0 is a server that takes none, and that is a refusal.
	if n, found := imageCap(lower); found && n > 0 {
		return false
	}
	for _, p := range visionRefusalPhrases {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return false
}

// imageCountLimit and imageCountLimitSet match vLLM's per-prompt limit on
// images, with the number it allows, in the two ways vLLM has worded it:
// "At most 1 image(s) may be provided in one prompt.", and "You set or
// defaulted to '{"image": 1}' in `--limit-mm-per-prompt`, but passed 2
// image items in the same prompt." (whose quotes may arrive escaped,
// inside a JSON error body).
var (
	imageCountLimit    = regexp.MustCompile(`at most (\d+) image`)
	imageCountLimitSet = regexp.MustCompile(`\\?"image\\?"\s*:\s*(\d+)`)
)

// imageCap reads a lowercased error message for vLLM's image limit:
// the number it allows, and whether the message is one at all.
func imageCap(lower string) (int, bool) {
	m := imageCountLimit.FindStringSubmatch(lower)
	if m == nil && strings.Contains(lower, "limit-mm-per-prompt") {
		m = imageCountLimitSet.FindStringSubmatch(lower)
	}
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	return n, true
}

// ImageCountLimit reads a server's refusal of a request for carrying more
// images than it takes, and the number it takes. vLLM's words, set by its
// --limit-mm-per-prompt: "At most 1 image(s) may be provided in one
// prompt." ok is false for any other error, and for a limit of zero,
// which is a server that takes no images (see isVisionRefusal).
func ImageCountLimit(err error) (n int, ok bool) {
	if err == nil {
		return 0, false
	}
	n, found := imageCap(strings.ToLower(err.Error()))
	if !found || n <= 0 {
		return 0, false
	}
	return n, true
}

func isRefusalPhrase(name string) bool {
	for _, p := range visionRefusalPhrases {
		if name == p {
			return true
		}
	}
	return false
}

// withoutName is s with each occurrence of name that stands on its own
// (no letter or digit on either side) blanked out. On its own, so a model
// called "m" does not take the m out of "image".
func withoutName(s, name string) string {
	if name == "" {
		return s
	}
	alnum := func(b byte) bool { return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' }
	var out strings.Builder
	written, from := 0, 0
	for {
		j := strings.Index(s[from:], name)
		if j < 0 {
			break
		}
		i := from + j
		end := i + len(name)
		if (i > 0 && alnum(s[i-1])) || (end < len(s) && alnum(s[end])) {
			from = i + 1
			continue
		}
		out.WriteString(s[written:i])
		out.WriteString(" ")
		written, from = end, end
	}
	out.WriteString(s[written:])
	return out.String()
}

// toolCallsAsText rewrites the history's tool calls and tool results as
// text, for a request that offers no tools.
//
// Both Claude APIs refuse a request whose history holds a tool call or a
// tool result and that defines no tools. Bedrock's Converse says "The
// toolConfig field must be defined when using toolUse and toolResult
// content blocks"; the Anthropic API says "Requests which include tool_use
// or tool_result blocks must define tools". A request with no tools cannot
// be continuing a tool call. The compaction call is one: it asks for a
// summary of a history that is mostly tool calls, and on Bedrock it failed
// with a 400 every time. As text, what was called and what came back stay
// where the model can read them.
//
// The caller's messages are not changed; a message with a tool block is
// copied before it is rewritten.
func toolCallsAsText(msgs []Message) []Message {
	names := map[string]string{}
	out := msgs
	copied := false
	for i, m := range msgs {
		has := false
		for _, b := range m.Content {
			if b.Type == BlockToolUse || b.Type == BlockToolResult {
				has = true
				break
			}
		}
		if !has {
			continue
		}
		if !copied {
			out = append([]Message(nil), msgs...)
			copied = true
		}
		blocks := make([]Block, 0, len(m.Content))
		for _, b := range m.Content {
			switch b.Type {
			case BlockToolUse:
				names[b.ToolUseID] = b.ToolName
				blocks = append(blocks, TextBlock(fmt.Sprintf("[Called tool %s with input %s]", b.ToolName, SendableToolInput(b.ToolInput))))
			case BlockToolResult:
				name := names[b.ToolUseID]
				if name == "" {
					name = b.ToolUseID
				}
				head := "Result of tool " + name
				if b.IsError {
					head = "Tool " + name + " returned an error"
				}
				blocks = append(blocks, TextBlock("["+head+"]\n"+b.ToolResultContent))
			default:
				blocks = append(blocks, b)
			}
		}
		m.Content = blocks
		out[i] = m
	}
	return out
}

// SendableToolInput is a tool call's arguments as they go back to a model in
// the history: as they are when they are a JSON object, and "{}" otherwise.
//
// A model can write arguments that are not JSON at all: a closing brace left
// off, a quote escaped that should have ended the string. The call is kept in
// the history, because the result answering it is there too, and every
// endpoint refuses it on the way back: LiteLLM cannot convert it, Anthropic's
// encoder cannot serialise it, Bedrock cannot unmarshal it. The request was
// refused, and so was every one after it, since each carries the same
// history: the conversation could not go on. What the model actually wrote
// stays in the session log; the result of the call says what was wrong.
func SendableToolInput(raw json.RawMessage) json.RawMessage {
	if IsToolInputObject(raw) {
		return raw
	}
	return json.RawMessage("{}")
}

// IsToolInputObject reports whether raw is a JSON object, the only shape
// every endpoint takes as a tool call's arguments.
func IsToolInputObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed)
}

// maxErrorBody is how much of an endpoint's error reply goes into the error:
// enough that a cause written after a long preamble is still there for
// isContextOverflow, isVisionRefusal and the fallback decisions to find,
// and a bound on a reply that would otherwise be held and printed whole.
const maxErrorBody = 16 << 10

// echoMarker is where LiteLLM starts printing the request back after the
// cause of a refusal: every message of the conversation, on a line of its
// own.
const echoMarker = "Received Messages="

// errorBody reads an endpoint's error reply for the error it becomes: up to
// maxErrorBody, and with the request LiteLLM echoes after the cause left
// out.
//
// The echo was the conversation printed into the transcript as one error.
// It is also text the retry and fallback decisions search for phrases such
// as "quota" or "server error", so a conversation that happened to contain
// one made a request that is refused every time look worth sending again.
// The cause comes before it, so the cut keeps the cause.
// sseData is the value of a server-sent event's data line, and whether
// line is one. The space after the colon is optional (one is removed when
// there), and servers built on Spring, among others, leave it out: a
// reader that required it read their whole reply as nothing. (Found by
// review.)
func sseData(line string) (string, bool) {
	data, ok := strings.CutPrefix(line, "data:")
	if !ok {
		return "", false
	}
	return strings.TrimPrefix(data, " "), true
}

func errorBody(r io.Reader) string {
	data, _ := io.ReadAll(io.LimitReader(r, maxErrorBody+1))
	if i := echoStart(data); i >= 0 {
		return trimLineEnds(string(data[:i])) + " [the request it echoed back is left out]"
	}
	if len(data) <= maxErrorBody {
		return string(data)
	}
	cut := maxErrorBody
	for cut > 0 && data[cut]&0xC0 == 0x80 {
		cut--
	}
	return string(data[:cut]) + fmt.Sprintf(" [cut at %d KB]", maxErrorBody>>10)
}

// echoStart is where LiteLLM's echo of the request begins in data, or -1.
// Only the marker at the start of a line, after a cause that names LiteLLM:
// the same words anywhere else are part of the cause, and cutting there
// would drop the rest of it.
func echoStart(data []byte) int {
	for off := 0; ; {
		i := bytes.Index(data[off:], []byte(echoMarker))
		if i < 0 {
			return -1
		}
		i += off
		head := data[:i]
		// Inside a JSON string the line break is the two characters \n.
		line := bytes.TrimRight(head, " \t")
		atLineStart := bytes.HasSuffix(line, []byte("\n")) || bytes.HasSuffix(line, []byte(`\n`))
		if atLineStart && bytes.Contains(bytes.ToLower(head), []byte("litellm")) {
			return i
		}
		off = i + len(echoMarker)
	}
}

// trimLineEnds drops the spaces and line breaks a cut leaves at the end,
// written out or escaped as they are inside a JSON string.
func trimLineEnds(s string) string {
	for {
		t := strings.TrimRight(s, " \t\r\n")
		for _, esc := range []string{`\n`, `\r`, `\t`} {
			t = strings.TrimSuffix(t, esc)
		}
		if t == s {
			return t
		}
		s = t
	}
}

// wrapVisionRefusal turns an endpoint's refusal into the sentence
// somebody can act on: which model would not take the image, and what to
// do instead. Every other error passes through untouched.
//
// Sending the message again without the image is not one of the things to
// do: the image is in the conversation and goes with every request after
// it, to a model whose profile says it is sent images. The profile is what
// changes that.
func wrapVisionRefusal(err error, model string) error {
	if !isVisionRefusal(err, model) {
		return err
	}
	return fmt.Errorf("%w\n\nhint: %s appears not to accept images. Set \"vision\": false on its profile "+
		"so images are left out of its requests, or switch to a model with vision using \"/model\"", err, model)
}
