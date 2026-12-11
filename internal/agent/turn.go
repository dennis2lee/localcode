package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"localcode/internal/config"
	"localcode/internal/events"
	"localcode/internal/hooks"
	"localcode/internal/prompt"
	"localcode/internal/provider"
	"localcode/internal/tools"
	"localcode/internal/trace"
)

// sendWithModelText drives one full agent turn. displayText is what gets
// recorded as the message.user event (what the user actually typed);
// modelText is what the model receives as the user turn's content — they
// differ for /skill <name> and custom commands, where the model needs the
// expanded body but the transcript should stay readable. agentOverride and
// modelOverride, if non-empty, apply for this turn only (a custom
// command's "agent"/"model" frontmatter) without changing the session's
// standing agent.
//
// origin describes the opening message when it is not simply what the
// person typed: which entry the message as a whole belongs to, and
// which parts of it came from somewhere else. A command expansion is
// the case that needs both, since it can splice a file and the output
// of a shell command into the middle of its own text.
func (l *Loop) sendWithModelText(ctx context.Context, sessionID, agentName, displayText, modelText, agentOverride, modelOverride string, origin ...messageOrigin) error {
	resolveAgent := agentName
	if agentOverride != "" {
		resolveAgent = agentOverride
	}

	// The source tag for the user message this turn opens with, when it
	// is not the user's own typing: a skill body, a command expansion.
	// It travels on the message block rather than in a slice here,
	// because the message outlives this call and the slice does not.
	openingSource := ""
	var openingSpans []provider.BlockSource
	openingAuto := false
	var openingImages []provider.Block
	if len(origin) > 0 {
		openingSource, openingSpans, openingAuto, openingImages = origin[0].source, origin[0].spans, origin[0].auto, origin[0].images
	}
	// A sub-agent's first message is the task its parent wrote. The
	// parent's own manifest names it too, from the tool_use block that
	// carries it, but the child's request is the one nobody was
	// describing: the same text arrives here as the turn's opening
	// message and used to be indistinguishable from something a person
	// typed.
	if d, ok := delegatedTaskFrom(ctx); ok && d.task == modelText && openingSource == "" {
		openingSource = childInputEntry(d.agent, d.task).ID
	}
	// The prompt a model booked for a scheduled run is a task in the same
	// sense: a model in the booking conversation wrote it, and the run
	// exists to carry it out. The run's request named nothing here, and an
	// opening message that names nothing reads as the person's. A prompt a
	// person booked carries no mark and stays that way. See
	// Scheduler.AddByModel.
	if openingSource == "" && modelWrittenPrompt(ctx, modelText) {
		openingSource = childInputEntry(resolveAgent, modelText).ID
	}

	// One trace id per turn, inherited rather than minted when this turn
	// is itself a sub-agent's. Everything below writes under it, and so
	// does every tool call and every delegation that comes out of it.
	ctx, traceID := traceCtx(ctx)

	// One Smart Agent answer for this whole turn, taken here and pinned to
	// the context every part of it runs under. A turn admitted with the
	// specialists' tool allowlist keeps it even if the switch is flipped
	// while it is in a tool loop, and so do its cache markers, its
	// credential guards and its trace records. A delegation arrives with
	// its parent's snapshot already set and keeps that instead. See
	// config.WithSmartAgent.
	ctx = l.pinSmart(ctx)
	// Which conversation this turn belongs to, from here rather than from
	// runTools alone. It was set only around the tool calls, which was
	// enough while nothing before them asked — and then hiddenTools began
	// asking the permission resolver whether a tool could be authorized
	// at all, which is a question about a session. Without this the
	// resolver could not see the session's own switches, so a one-shot
	// run with --skip-permissions looked exactly like one without.
	//
	// Safe to set early: every reader either wants it or ignores its
	// absence, and runTools setting it again is the same value.
	ctx = WithSessionID(ctx, sessionID)
	// Whether this turn has the browser, kept for the whole turn: see
	// browserUsable.
	ctx = l.pinBrowser(ctx, sessionID)
	// And apps and remote desktops: see appsReach and RDPTool.reach.
	ctx = l.pinApps(ctx, sessionID)
	ctx = l.pinRDP(ctx, sessionID)
	ctx = config.WithAgent(ctx, resolveAgent)
	// Who is working on this, for the delegation tools: see
	// delegation_chain.go.
	ctx = withAgentInChain(ctx, resolveAgent)

	profileName, profile, err := l.profileFor(ctx, sessionID, resolveAgent)
	if err != nil {
		return fmt.Errorf("resolve profile for agent %q: %w", resolveAgent, err)
	}

	// Per-agent system prompt addition and tool scoping — this is what
	// makes agentName more than just a model choice. An empty AgentConfig
	// (agent not found, or found with no Prompt/Tools set) is a no-op:
	// same behavior as before per-agent config existed.
	agentCfg := l.agentConfig(ctx, resolveAgent)
	// Whether this model is sent images, before the tool list is built:
	// view_image is offered only when it is. See view_image.go.
	sees := l.seesImages(ctx, profile, modelOverride).sees

	// The tool allowlist for this turn, resolved before the prompt is
	// assembled rather than after, so the assembly can condition on the
	// tools the model will actually be offered. Read once here for the
	// same reason it always was: flipping Smart Agent off mid-turn must
	// not leave the model holding a tool_use for a tool the next
	// request no longer advertises.
	ctx = withViewsImages(ctx, sees)
	ctx = withImageLimit(ctx, l.imageLimitFor(profileWithModel(profile, modelOverride)))
	allowedTools := l.toolsForTurn(ctx, agentCfg)
	advertised := l.Tools.NamesFor(ctx, allowedTools)
	// The list a fallback is derived from: the one a model that sees would
	// be offered, less view_image for a fallback that cannot (see
	// fallbackTools). Taken from the first model's own list, a turn that
	// started on a model that cannot see offered view_image to no
	// fallback, including one that can.
	turnTools := l.toolsForTurn(withViewsImages(ctx, true), agentCfg)

	// Before the prompt is built from it: a conversation's first turn
	// counts toward the memory retirement clock and may retire notes,
	// and the prompt should not recall a note that has just gone.
	l.startMemoryTurn(sessionID)

	run, err := l.buildRun(ctx, sessionID, resolveAgent, agentCfg, profileName, profile, modelOverride, 0, advertised)
	if err != nil {
		return err
	}
	// Where to go if this model will not answer. Empty unless Smart Agent
	// is on and the profile names somewhere. See fallback.go.
	chain := l.fallbackChain(ctx, run.profile)
	chainAt := 0

	turnStarted := time.Now()
	l.traceSpan(ctx, traceID, sessionID, trace.SpanTurnStart, trace.Record{
		Agent: resolveAgent, Profile: run.profileName, Model: run.profile.Model, Provider: run.profile.Provider,
	})

	// Tokens-per-second describes the turn about to run, not the one
	// before it, so the accumulator starts empty here.
	l.startTurnRate(sessionID)

	// The count was taken over the request before this one, and an agent
	// switch, Smart Agent or the MCP tools may have changed its fixed part
	// since. Before anything is decided from it.
	l.rebaseUsage(sessionID, run.system, l.Tools.SpecsFor(ctx, allowedTools))

	compactions := 0
	if l.maybeAutoCompact(ctx, sessionID, run.client, run.profile, run.system, run.systemBlocks) {
		compactions++
		// No compact span here. compactHistory writes the one lifecycle
		// record when the history is actually replaced; a second one
		// from the caller made an automatic compaction two compact
		// records where a manual one is a single record, and the count
		// this line existed to convey is already on the turn.end record
		// as Compactions.
		l.runCompactHook(ctx, sessionID, "automatic")
	}

	// The agent was switched since the last turn: the model is told so,
	// and given the tools it has now, before the history it reads says
	// otherwise. Only on a turn somebody opened by hand: a delegated task
	// or localcode's own nudge never follows a switch the model should be
	// told about. Read before this turn's own message is in the log. See
	// agent_switch_notice.go.
	if _, delegated := delegatedTaskFrom(ctx); !delegated && !openingAuto && l.agentSwitchedSinceLastTurn(sessionID) {
		modelText, openingSpans = withAgentSwitchNotice(modelText, openingSpans, resolveAgent, advertised)
	}

	// modelText differs from displayText for /skill <name>, custom
	// commands, and /init — the transcript shows the short command the
	// user typed, but the model needs the expanded body. Persist both so
	// rehydrateHistory can reconstruct the exact message the model saw,
	// not just what's shown on screen.
	userMsgData := map[string]any{"text": displayText}
	if modelText != displayText {
		userMsgData["model_text"] = modelText
	}
	// The source id, not the classification: rehydration looks the
	// entry back up from it, so the event log carries one string and
	// the constructors stay the single definition of what that string
	// means.
	if openingSource != "" {
		userMsgData["source"] = openingSource
	}
	if len(openingSpans) > 0 {
		userMsgData["sources"] = openingSpans
	}
	if openingAuto {
		userMsgData["auto"] = true
	}
	if len(openingImages) > 0 {
		imgs := make([]events.Image, 0, len(openingImages))
		for _, b := range openingImages {
			if b.Type == provider.BlockImage {
				imgs = append(imgs, events.Image{
					MediaType: b.MediaType,
					Data:      b.Data,
				})
			}
		}
		if len(imgs) > 0 {
			userMsgData["images"] = imgs
		}
	}
	l.Store.Append(sessionID, events.TypeUserMessage, userMsgData)
	// A new turn: forget which files the last one had already copied, so
	// this one takes its own pre-images. See checkpoint.go.
	l.beginTurn(sessionID)

	content := make([]provider.Block, 0, 1+len(openingImages))
	if modelText != "" || len(openingImages) == 0 {
		content = append(content, provider.Block{
			Type: provider.BlockText, Text: modelText,
			Source: openingSource, Sources: openingSpans,
		})
	}
	content = append(content, openingImages...)

	l.appendHistory(sessionID, provider.Message{
		Role:    provider.RoleUser,
		Content: content,
	})

	// Rescues come in two kinds, in order.
	//
	// The first summarizes, which is what the session wants: it keeps the
	// meaning of the conversation and costs a model call. Every one after
	// it is a forced trim, which is what the session needs when that was
	// not enough — it cannot fail, because it is allowed to cut into the
	// messages themselves, and each one cuts deeper than the last.
	//
	// Summarizing twice would be the wrong second attempt: a second
	// overflow after a successful compaction means the trouble is not the
	// length of the history, and asking the model again would spend the
	// rest of the window finding that out.
	rescues := 0
	// How often this turn has asked the model it is on again with fewer
	// images for its server's cap; reset when a fallback moves the turn
	// on. Learning a cap lowers what the next request carries, so one
	// retry per model is all it takes; the bound is for the day that stops
	// being true, when the same refusal would otherwise be asked forever.
	// The chain of fallbacks is finite, so the turn is bounded too.
	imageCapRetries := 0
	// How many times this turn has moved down the fallback chain. Reported
	// with the turn rather than kept for its own sake: a session that is
	// quietly answering on the third model in the chain is a fact about
	// what the answers cost and how good they are.
	fallbacks := 0
	// Same-endpoint retries: how many this turn has spent in total, and
	// how many against the endpoint currently being asked. The second
	// resets when a fallback moves the turn elsewhere and when an answer
	// arrives, so each endpoint gets its own bounded allowance rather
	// than the first one spending everyone's.
	retries := 0
	// A retry that has served its backoff and is waiting for the request
	// to actually leave. Committed at the provider call, so a turn
	// blocked by a hook in between counts nothing. See pendingRetry.
	var pending pendingRetry
	sameTries := 0
	trimBudget := l.contextWindow(ctx, run.profile) / 2

	// State for keep_going: whether this turn has actually done anything
	// yet, whether the last thing it did was refused, and how many times
	// the model has already been told to carry on. See keepGoing.
	ranTools := false
	lastRefused := false
	nudgedSinceWork := false
	nudges := 0
	// Whether the request being built is the question keep_going asks,
	// which goes out with the tools defined but not callable. See
	// keepGoingVerdictPrompt for why that is the whole design.
	askingVerdict := false
	// Every tool call this turn has already made, so a carry-on that only
	// repeats them can be told from one that does something. A model told
	// to continue when it had in fact finished does not argue: it re-reads
	// a file or re-runs the build, and that used to count as work and buy
	// another nudge. See keepGoing.
	madeCalls := map[string]bool{}
	// Consecutive steps that asked for nothing this turn had not already
	// asked for. See the ceiling at the bottom of the loop.
	repeats := 0
	// Tool-using iterations taken by this turn. When it reaches agentCfg.Steps,
	// tools are withheld on the next request to force a text-only response.
	toolSteps := 0
	forceTextOnly := false

	// The images the person attached to this turn's message, and whether
	// they have been told those did not reach the model that answered.
	attachedImages := countImages([]provider.Message{{Content: openingImages}})
	imagesNoticed := false
	// And whether they have been told that a server's cap on images in a
	// request left some of them out. See image_limit.go.
	capNoticed := false

	// endTurn is how a turn that finished is closed: on the record, and
	// to a Stop hook. Every way of finishing goes through it; a turn
	// ended by a tool or by the repeat guard used to skip both. (Found by
	// review.)
	endTurn := func(finish string) {
		l.traceSpan(ctx, traceID, sessionID, trace.SpanTurnEnd, trace.Record{
			Agent: resolveAgent, Profile: run.profileName, Model: run.profile.Model,
			DurationMS: time.Since(turnStarted).Milliseconds(),
			Fallbacks:  fallbacks, Retries: retries, Compactions: compactions, FinishReason: finish,
		})

		if len(l.Config.Hooks) > 0 {
			// Fire-and-forget: a Stop hook is purely a notification
			// point here (e.g. "ping me when a turn finishes") — its
			// block decision, if any, has no effect, since there's no
			// well-defined "keep going without a new user turn" flow
			// to force.
			hooks.Run(ctx, l.Config.Hooks, hooks.EventStop, l.SessionDir(sessionID), map[string]any{"session_id": sessionID})
		}
	}

turn:
	for {
		messages := l.requestHistory(ctx, sessionID)
		// Sized once, and kept: a notice about how this reply ended has to
		// describe this request, and recomputing it after the reply would
		// count the reply as input. See requestSizing.
		sizing := l.sizeRequest(ctx, sessionID, run, messages)

		req := provider.ChatRequest{
			Model:        run.profile.Model,
			System:       run.system,
			SystemBlocks: run.systemBlocks,
			Messages:     messages,
			Tools:        l.Tools.SpecsFor(ctx, allowedTools),
			// Sized against what is left of the window rather than taken
			// from config as-is. A max_tokens larger than the room
			// remaining is refused by the server as one total that does
			// not fit — see context_budget.go for the arithmetic and the
			// error it produces.
			MaxTokens:   sizing.sent,
			Temperature: run.profile.Temperature,
			TopP:        run.profile.TopP,
			TopK:        run.profile.TopK,
			// The stable half of the request is the tools and the system
			// prompt, and in an agent session it is the same bytes every
			// turn. Marking it is the single largest cost saving
			// available, and it is part of the Smart Agent bundle because
			// it changes the shape of the request on the wire: a
			// breakpoint the provider does not honour is harmless, and it
			// is still not a change to make to everyone's requests
			// silently. See provider.ChatRequest.CachePrefix.
			CachePrefix: l.smartOn(ctx),
			// Fixed when the run was built, like every other field here.
			// Read per iteration, a level changed between two tool
			// round-trips changed the shape of the requests inside one
			// turn. See modelRun.effort.
			Effort: run.effort,
		}
		if askingVerdict {
			req.ToolChoice = provider.ToolChoiceNone
		}
		if forceTextOnly {
			req.Tools = nil
			req.ToolChoice = provider.ToolChoiceNone
		}

		// The last chance to say no, and the point where a policy can add
		// context the model would not otherwise have. Injected text goes
		// on the end of the system prompt, which does mean a hook that
		// injects on every call gives up system-prompt caching for that
		// session — a trade the person who wrote the hook is making
		// deliberately.
		// The request this iteration actually sends, described.
		//
		// The tool definitions are part of that: a tool description
		// steers the model exactly as a system instruction does, and an
		// MCP server's description is written by another process. They
		// stay native tool definitions on the wire and gain a manifest
		// identity here, so the record covers the whole model-visible
		// surface rather than the system block alone.
		// Derived from the messages this request carries, not from what
		// this invocation happened to build. A tool result stays in
		// history and is sent again on every later request, including
		// the next user turn and the ones after a restart; naming it
		// only on the request that first carried it made every manifest
		// after that one say the request contained no external content.
		iterManifest := run.manifest.WithRuntimeEntries(
			append(toolEntries(req.Tools), historyEntries(messages, l.isDelegatedSession(sessionID))...)...)
		if len(l.Config.Hooks) > 0 {
			out := hooks.RunOutcome(ctx, l.Config.Hooks, hooks.EventPreModel, l.SessionDir(sessionID), map[string]any{
				"session_id": sessionID,
				"agent":      resolveAgent,
				"model":      run.profile.Model,
				"provider":   run.profile.Provider,
			})
			if out.Blocked {
				reason := out.Reason
				if reason == "" {
					reason = "blocked by a pre_model hook"
				}
				l.Store.Append(sessionID, events.TypeError, map[string]any{"error": reason})
				return fmt.Errorf("pre_model hook: %s", reason)
			}
			var hookEntries []prompt.Entry
			for i, extra := range out.Context {
				req.System = req.System + "\n\n" + extra
				req.SystemBlocks = append(req.SystemBlocks, provider.SystemBlock{Text: extra, Asset: "hook.pre_model"})
				req.CachePrefix = false
				// The request was sized before the hook ran, and the
				// hook's text is part of what the provider reads. Sized
				// again with it counted, so a large injection cannot
				// push the request over, and so the notice about a reply
				// that hit its cap describes the request that was sent.
				sizing = sizing.grow(extra)
				req.MaxTokens = sizing.sent
				// The occurrence suffix rather than a separate literal,
				// so the id every call can produce starts with the same
				// text a reader can find. See
				// TestTheInventoryAndTheCodeNameTheSameEntries, which
				// takes the emitted ids from the syntax.
				suffix := ""
				if i > 0 {
					suffix = fmt.Sprintf("#%d", i+1)
				}
				// On the record as a runtime asset: hook text joins the
				// request after assembly by nature (a hook runs per
				// request), and the manifest carrying its identity, hash
				// and size is what keeps the one part of the prompt no
				// inventory can pre-declare from also being the one part
				// nobody can see.
				hookEntries = append(hookEntries, prompt.RuntimeEntry(
					"hook.pre_model"+suffix, prompt.KindRuntimeReminder, prompt.FromHook, prompt.TrustUser,
					prompt.PlaceSystem, extra, "injected by a pre_model hook for this request"))
			}
			iterManifest = iterManifest.WithRuntimeEntries(hookEntries...)
		}

		// The hooks have allowed this request and it is going out, which
		// is the moment a retry becomes an attempt rather than an
		// intention. A context that ended in between means it is not
		// going out after all: nothing is counted and the turn stops.
		if !l.commitRetry(ctx, traceID, sessionID, run, &pending, &sameTries, &retries) {
			return ctx.Err()
		}

		// The complete record of this request, written before it goes.
		// Everything model-visible that this iteration adds is already
		// in it, so the manifest the trace names describes what was
		// sent rather than what was planned.
		iterManifest.At = time.Now()
		l.Manifests.Put(iterManifest)

		trRun := run
		trRun.manifest = iterManifest

		callStarted := time.Now()
		stream, err := run.client.Chat(ctx, req)
		if err != nil {
			l.traceModel(ctx, traceID, sessionID, trRun, streamUsage{}, "", time.Since(callStarted), err)
			l.forgetVisionOnRefusal(run.profile, err)
			// A server that takes fewer images than this request carried
			// is asked again at once with as many as it takes. Only when
			// the request carried more: one already within the cap is
			// refused for some other reason, and asking again would
			// repeat it.
			if n, ok := l.learnImageLimit(run.profile, err, countImages(req.Messages)); ok && imageCapRetries < maxImageCapRetries {
				imageCapRetries++
				capNoticed = true
				ctx = withImageLimit(ctx, l.imageLimitFor(run.profile))
				l.Store.Append(sessionID, events.TypeError, map[string]any{
					"error":     imageLimitNotice(run, n),
					"recovered": true,
				})
				continue
			}
			// Too long is a recoverable condition, not an error to hand
			// back: compacting is exactly what the session needs and what
			// the user would have to do by hand anyway. Reported in the
			// transcript either way, so a turn that took a detour through
			// a summary does not look like it simply took a while.
			if isContextOverflow(err) && rescues < maxRescues {
				rescues++
				if rescues == 1 {
					l.Store.Append(sessionID, events.TypeError, map[string]any{
						"error":     "the conversation no longer fits in this model's context window; summarizing it and retrying",
						"recovered": true,
					})
					if cerr := l.compactHistory(ctx, sessionID, run.client, run.profile, run.system, run.systemBlocks, "", CompactRescue); cerr == nil {
						compactions++
						// Likewise no compact span: compactHistory
						// records the replacement, and why this one
						// happened is the rescue's own business, which
						// the error record beside it already says.
						l.runCompactHook(ctx, sessionID, "overflow")
						continue
					} else {
						l.failedCompaction(sessionID, map[string]any{
							"error":     fmt.Sprintf("could not summarize to recover space (%v); trimming instead", cerr),
							"recovered": true,
						}, cerr)
					}
				}
				// Second time, or the summary itself could not be made:
				// stop negotiating and make it fit. forceFit drops from
				// the front and then cuts into what is left, so unlike
				// summarizing there is no way for it not to work — which
				// matters, because this is the difference between a
				// session that carries on and one that is finished.
				//
				// Each refusal cuts deeper than the last, rather than
				// trying the same size again. shrinkBudget takes the
				// history's measured size into account precisely because
				// the estimate cannot be trusted to be right about the
				// window: a request the server has just refused can
				// measure as comfortably fitting on this side, and a
				// budget derived from the window alone would then cut
				// nothing and lose the turn.
				//
				// Measured, and cut, as this model is sent it. A model that
				// is not sent images was charged 1,600 tokens for each one
				// still in the history, which made the text around an image
				// in the newest message, the one that cannot be dropped,
				// the part cut to make room for it. What a trim keeps then
				// carries the notes rather than the images: it is the
				// rescue of last resort, and it cuts into text as well.
				toTrim := asSent(ctx, l.history(sessionID))
				trimBudget = shrinkBudget(trimBudget, run.system, sendableHistory(toTrim))
				trimmed, changed := forceFit(run.system, toTrim, trimBudget)
				if changed {
					l.setHistory(sessionID, trimmed)
					// "history_replaced" because the trim goes through
					// setHistory, which drops the usage count, and a
					// client's context gauge has to let go of its reading
					// with it: the turn can still fail after this, and
					// then no usage event comes to replace the old fill.
					l.Store.Append(sessionID, events.TypeError, map[string]any{
						"error":            "still too long — the oldest part of the conversation has been dropped so this turn can continue",
						"recovered":        true,
						"history_replaced": true,
					})
					continue
				}
			}
			// The model will not answer, and there is somewhere else to
			// ask. Everything the profile decides is re-derived, prompt
			// included: a fallback on another family gets the policy and
			// the quirk note written for it, not the ones written for the
			// model that just failed.
			//
			// worthFallingBackOver is what makes "somewhere else" mean
			// anything. A request another endpoint would refuse in exactly
			// the same way — a bad parameter, a tool schema the API will
			// not take — is not a reason to ask three more models the same
			// broken question, and walking the chain over it buries the
			// configuration error that actually needs fixing under
			// whatever the last model in the chain said.
			// A transient failure is asked about again here first, so a
			// single 429 does not move the conversation to a different
			// model and a different cache prefix. Only when the bounded
			// retries are spent, or the cause is not the transient kind,
			// does the chain get consulted. A turn cancelled during the
			// backoff stops here instead: walking the chain with a dead
			// context would record fallbacks no provider ever saw.
			switch l.maybeRetrySameEndpoint(ctx, sessionID, run, err, &sameTries, &pending) {
			case retryReady:
				continue
			case retryCancelled:
				l.Store.Append(sessionID, events.TypeError, map[string]any{"error": err.Error()})
				return fmt.Errorf("chat request: %w", err)
			}
			// Each entry in turn: one that cannot be built (a profile
			// whose provider this config does not define) is passed
			// over for the next, rather than ending the turn on the
			// first model's error. (Found by review.)
			for next, ok := l.nextFallback(chain, &chainAt, err); ok; next, ok = l.nextFallback(chain, &chainAt, err) {
				// A model that cannot see is not offered view_image, here
				// as at the start of a turn, and before the prompt for it
				// is assembled from the tools on offer.
				allowedTools, advertised = l.fallbackTools(ctx, turnTools, l.seesImages(ctx, next.profile, modelOverride).sees)
				if newRun, berr := l.buildRun(ctx, sessionID, resolveAgent, agentCfg, next.name, next.profile, modelOverride, chainAt, advertised); berr == nil {
					l.reportFallback(sessionID, run, newRun, err)
					fallbacks++
					l.traceSpan(ctx, traceID, sessionID, trace.SpanFallback, trace.Record{
						Profile: newRun.profileName, Model: newRun.profile.Model, Provider: newRun.profile.Provider,
						Fallbacks: fallbacks, Error: err.Error(),
					})
					l.runRetryHook(ctx, sessionID, run, newRun, err)
					run = newRun
					// The next request is the fallback's, under its own
					// system prompt and tools.
					l.rebaseUsage(sessionID, run.system, l.Tools.SpecsFor(ctx, allowedTools))
					// A model that cannot see is sent no image from here
					// on. One already in the history stays there.
					ctx = withViewsImages(ctx, l.seesImages(ctx, run.profile, "").sees)
					ctx = withImageLimit(ctx, l.imageLimitFor(run.profile))
					// A new endpoint gets its own retry allowance, and
					// any retry still pending belonged to the old one.
					sameTries = 0
					imageCapRetries = 0
					pending = pendingRetry{}
					// The trim budget belongs to the old window.
					trimBudget = l.contextWindow(ctx, run.profile) / 2
					continue turn
				}
			}
			l.Store.Append(sessionID, events.TypeError, map[string]any{"error": err.Error()})
			return fmt.Errorf("chat request: %w", err)
		}

		assistantBlocks, toolUses, stopReason, usage, err := l.consumeStream(sessionID, stream, l.foldsThinking(run.profile))
		l.traceModel(ctx, traceID, sessionID, trRun, usage, stopReason, time.Since(callStarted), err)
		if len(l.Config.Hooks) > 0 {
			// Fire and forget: the reply is already here, so there is
			// nothing left to block. This is the point for logging what a
			// model actually cost, or for reacting to a truncated answer.
			hooks.Run(ctx, l.Config.Hooks, hooks.EventPostModel, l.SessionDir(sessionID), map[string]any{
				"session_id":    sessionID,
				"agent":         resolveAgent,
				"model":         run.profile.Model,
				"stop_reason":   stopReason,
				"input_tokens":  usage.inputTokens,
				"output_tokens": usage.outputTokens,
				"cache_read":    usage.cacheRead,
			})
		}
		if err != nil {
			l.forgetVisionOnRefusal(run.profile, err)
			// As for a request refused outright, when the stream had not
			// said anything yet.
			if !firstOutput(assistantBlocks) {
				if n, ok := l.learnImageLimit(run.profile, err, countImages(req.Messages)); ok && imageCapRetries < maxImageCapRetries {
					imageCapRetries++
					capNoticed = true
					ctx = withImageLimit(ctx, l.imageLimitFor(run.profile))
					l.Store.Append(sessionID, events.TypeError, map[string]any{
						"error":     imageLimitNotice(run, n),
						"recovered": true,
					})
					continue
				}
			}
			// A stream that died before saying anything can be asked
			// again elsewhere. One that had already written into the
			// transcript cannot: the conversation would end up carrying a
			// partial answer followed by a whole one.
			if !firstOutput(assistantBlocks) {
				// Same order as a request that failed outright: a
				// stream that died of a transient cause is re-asked
				// here before the chain is spent on it, and a turn
				// cancelled during the backoff ends rather than
				// consulting the chain.
				switch l.maybeRetrySameEndpoint(ctx, sessionID, run, err, &sameTries, &pending) {
				case retryReady:
					continue
				case retryCancelled:
					return err
				}
				// Past an entry that cannot be built, as above.
				for next, ok := l.nextFallback(chain, &chainAt, err); ok; next, ok = l.nextFallback(chain, &chainAt, err) {
					allowedTools, advertised = l.fallbackTools(ctx, turnTools, l.seesImages(ctx, next.profile, modelOverride).sees)
					if newRun, berr := l.buildRun(ctx, sessionID, resolveAgent, agentCfg, next.name, next.profile, modelOverride, chainAt, advertised); berr == nil {
						l.reportFallback(sessionID, run, newRun, err)
						fallbacks++
						l.traceSpan(ctx, traceID, sessionID, trace.SpanFallback, trace.Record{
							Profile: newRun.profileName, Model: newRun.profile.Model, Provider: newRun.profile.Provider,
							Fallbacks: fallbacks, Error: err.Error(),
						})
						l.runRetryHook(ctx, sessionID, run, newRun, err)
						run = newRun
						l.rebaseUsage(sessionID, run.system, l.Tools.SpecsFor(ctx, allowedTools))
						ctx = withViewsImages(ctx, l.seesImages(ctx, run.profile, "").sees)
						ctx = withImageLimit(ctx, l.imageLimitFor(run.profile))
						sameTries = 0
						imageCapRetries = 0
						trimBudget = l.contextWindow(ctx, run.profile) / 2
						continue turn
					}
				}
			}
			return err
		}
		// The endpoint answered, so the next failure is a new incident
		// with its own retry allowance rather than a continuation of the
		// last one.
		sameTries = 0
		// Said once an answer has come, not when the request went: a
		// fallback can still move the turn from a model that is not sent
		// images to one that is, and the notice would then describe a
		// request nobody answered. A reply with nothing in it, which is
		// what a turn cancelled before its first token reads as, is not
		// an answer either.
		if attachedImages > 0 && !viewsImages(ctx) && !imagesNoticed && len(assistantBlocks) > 0 {
			imagesNoticed = true
			l.Store.Append(sessionID, events.TypeError, map[string]any{
				"error":     imagesLeftOutNotice(run, attachedImages, l.knownSeesImages(run.profile, "").why),
				"recovered": true,
			})
		}
		// A cap learned earlier, in this conversation or another, leaves
		// out the attached images past it without any request being
		// refused, so nothing else would say so. The attached images are
		// the newest, so the ones past the cap are the ones left out.
		if cap := imagesPerRequest(ctx); viewsImages(ctx) && attachedImages > cap && cap < provider.MaxImagesPerRequest &&
			!capNoticed && len(assistantBlocks) > 0 {
			capNoticed = true
			l.Store.Append(sessionID, events.TypeError, map[string]any{
				"error":     capLeftOutNotice(run, cap, attachedImages),
				"recovered": true,
			})
		}
		if usage.hasUsage {
			// estimateTokens over the messages this count describes and
			// the reply about to join them, which together are what the
			// next request is measured against. The reply is in the
			// measurement so that it is never estimated from its
			// characters: its token count is in the same report, exact,
			// and a Korean reply measured by characters came out at a
			// third of what the provider had just counted.
			l.recordUsage(sessionID, run.profile.Model, l.contextWindow(ctx, run.profile),
				measureCall(run.system, messages, req.Tools, assistantBlocks), usage)
		}

		// Nothing is appended for a reply that produced nothing. A turn
		// cancelled before the first token gets here with no blocks —
		// the provider's stream goroutine returns on ctx.Done and closes
		// the channel without a terminal event, which reads as a clean
		// finish — and an assistant message with empty content is
		// rejected by name on the next request, for the rest of the
		// session's life. sendableHistory would drop it anyway; not
		// recording it keeps the in-memory history honest, and matches
		// what rehydrateHistory already reconstructs from the log.
		// A reply stopped after its reasoning and before its answer is
		// the same case: the reasoning is not sent back on a later turn,
		// and the log rebuilds no message from it.
		//
		// Calls this reply makes that will not be run, for one of the two
		// reasons below. Each is answered with a result saying so, the way
		// a cancelled call is, because every provider refuses a history
		// holding a tool call with no result after it. These were left
		// unanswered, and every request after the reply failed, on every
		// provider, for the rest of the session.
		//
		// A call from a reply cut off mid-write may also carry arguments
		// that stop partway, which is not JSON. The Anthropic adapter
		// cannot encode that, and a server parsing OpenAI arguments
		// refuses it. Its input goes into the history as "{}", and the
		// result says the arguments did not arrive whole.
		notRun, notRunWhy := callsNotRun(toolUses, forceTextOnly, stopReason)
		if len(notRun) > 0 {
			assistantBlocks = withSendableInputs(assistantBlocks, notRun)
		}
		if carriesContent(assistantBlocks) {
			l.appendHistory(sessionID, provider.Message{Role: provider.RoleAssistant, Content: assistantBlocks})
			// A memory note the reply names is a note it used. See
			// noteMemoryCitations.
			l.noteMemoryCitations(sessionID, assistantBlocks)
		}
		if len(notRun) > 0 {
			l.answerCallsNotRun(sessionID, notRun, notRunWhy)
		}

		// A reply that asked for tools is answered by running them,
		// whatever the server said about why it stopped.
		//
		// The stop reason used to be the gate, and local servers do not
		// agree on it: several report "stop" on a reply that carries tool
		// calls, and some send no finish_reason at all. The turn then ended
		// with the calls sitting in the transcript unrun — the model had
		// said what it was about to do and then, from the outside, simply
		// stopped, and the next prompt ("carry on") made it pick up again.
		//
		// max_tokens is the one exception: the reply was cut off mid-write,
		// so a tool call at the end of it has arguments that stop partway
		// through and running them means acting on a truncated instruction.
		// And once the cap has been reached, nothing the model asks for
		// is run. The request that follows the cap carries no tools, so a
		// server that honours the request returns none; one that does not
		// — a local model that keeps emitting tool_use out of habit, or a
		// gateway that ignores tool_choice — used to have every one of
		// them executed, which is the cap announced and not applied. The
		// calls are dropped here rather than refused one by one, because
		// the turn is over: the next thing that happens is the text-only
		// answer.
		if forceTextOnly && len(toolUses) > 0 {
			toolUses = nil
		}
		wantsTools := len(toolUses) > 0 && stopReason != "max_tokens"
		if askingVerdict && wantsTools {
			// The question went out with tool_choice "none" and the model
			// called a tool anyway: a server that does not carry the
			// field. The reply is then the carry-on itself, and it is
			// counted as one, so the budget still bounds it.
			askingVerdict = false
			nudges++
			nudgedSinceWork = true
			l.Store.Append(sessionID, events.TypeError, map[string]any{
				"error": fmt.Sprintf(
					"asked whether the task was complete, the model went on working instead (%d of %d — keep_going for %q)",
					nudges, l.effectiveKeepGoing(run.profile), run.profile.Model),
				"recovered": true,
			})
		}
		if !wantsTools {
			// A reply that ran into its own length cap is not a reply that
			// finished, and it is indistinguishable from one that did:
			// providers report it as stop_reason "max_tokens" and this
			// used to drop the fact on the floor, so the text simply
			// stopped, often mid-sentence, mid-function. The default cap
			// is deliberately modest, which makes this common rather than
			// exotic — and unexplained, someone reasonably concludes the
			// model is broken rather than that a number needs raising.
			if stopReason == "max_tokens" {
				// What of the reply the next request carries, where this
				// call's count said: a reasoning model's cut-off reply is
				// mostly reasoning, which is not sent back.
				if u, ok := l.getUsage(sessionID); ok && usage.hasUsage && u.CarriedKnown {
					sizing.carried = u.Carried
				}
				l.Store.Append(sessionID, events.TypeError, map[string]any{
					"error":     cutOffNotice(sizing, run.profileName, run.profile.Model),
					"recovered": true,
				})
			}
			// keep_going, in two requests rather than one, and neither
			// of them on a turn somebody has stopped: a cancelled stream
			// closes without a terminal event, which reads here as a
			// model that stopped with tools already run — so the
			// question would be appended to the history, the request
			// carrying it would die on the dead context, and the next
			// thing the person typed would arrive underneath "Is the
			// task you were given complete?".
			//
			// First the question, with the tools on the request but not callable,
			// so the only thing a finished model can do is say so; then,
			// only on an answer of MORE, the carry-on with the tools back.
			// Each is a user message, because that is the only thing a
			// model answers, and each is persisted as the message it is,
			// marked auto so no client shows it as something the person
			// typed. Without that record a daemon restarted mid-session
			// rebuilt the history with two assistant messages back to
			// back — a shape Bedrock rejects outright — and a
			// conversation the model remembered differently from how it
			// happened. localcode's own words arriving in a user-role
			// message are tagged on the block, and the tag stays with
			// the message for as long as the message is sent.
			if askingVerdict {
				askingVerdict = false
				text := replyText(assistantBlocks)
				if parseVerdict(text) == stopMore {
					nudges++
					nudgedSinceWork = true
					l.Store.Append(sessionID, events.TypeError, map[string]any{
						"error": fmt.Sprintf(
							"asked whether the task was complete, the model said steps remain (%q), so localcode told it to carry on (%d of %d — keep_going for %q)",
							verdictSummary(text), nudges, l.effectiveKeepGoing(run.profile), run.profile.Model),
						"recovered": true,
					})
					l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{
						"text": keepGoingPrompt, "auto": true, "source": "reminder.keep_going",
					})
					l.appendHistory(sessionID, provider.Message{
						Role:    provider.RoleUser,
						Content: []provider.Block{{Type: provider.BlockText, Text: keepGoingPrompt, Source: "reminder.keep_going"}},
					})
					continue
				}
				// DONE, or nothing that reads as MORE: taken at its word,
				// and said so, because the one-line answer sitting under
				// the model's real reply needs an explanation.
				l.Store.Append(sessionID, events.TypeError, map[string]any{
					"error": fmt.Sprintf(
						"asked whether the task was complete, the model answered %q, so the turn ended (keep_going for %q)",
						verdictSummary(text), run.profile.Model),
					"recovered": true,
				})
			} else if ctx.Err() == nil && !forceTextOnly && l.keepGoing(sessionID, run.profile, stopReason, assistantBlocks, ranTools, lastRefused, nudgedSinceWork, nudges) {
				askingVerdict = true
				l.Store.Append(sessionID, events.TypeUserMessage, map[string]any{
					"text": keepGoingVerdictPrompt, "auto": true, "source": "reminder.keep_going",
				})
				l.appendHistory(sessionID, provider.Message{
					Role:    provider.RoleUser,
					Content: []provider.Block{{Type: provider.BlockText, Text: keepGoingVerdictPrompt, Source: "reminder.keep_going"}},
				})
				continue
			}

			endTurn(stopReason)
			return nil
		}

		// Two different questions, two different tests.
		//
		// The repeat guard asks "did this step ask for anything it had not
		// already asked for", because a step that repeats every call it
		// has made has changed nothing and the next one has the same
		// input. The carry-on guard asks something narrower: did the nudge
		// produce a change, or only more looking. See changedSomething for
		// what that distinction cost when the two shared one test.
		fresh := newWork(madeCalls, toolUses)
		if fresh {
			repeats = 0
		} else {
			repeats++
		}
		// A carry-on is earned by a step that is BOTH: a call this turn
		// has not made, alongside one that can change the workspace.
		// New alone was the old test and it let a prodded model buy
		// another nudge by looking somewhere it had not looked; a change
		// alone would let it buy one by re-running the same command. Only
		// the pair is progress. See changedSomething.
		if fresh && changedSomething(toolUses) {
			nudgedSinceWork = false
		}
		// Kept for the notice below: a turn ended for repeating itself
		// should say what it repeated, not only that it did.
		lastCalls := toolUses
		resultBlocks, refused, ended := l.runTools(ctx, sessionID, toolUses, allowedTools, l.contextWindow(ctx, run.profile))
		ranTools = true
		lastRefused = refused
		// What was typed during the step goes to the model only if the
		// model is asked again. A turn ending here, at a tool that
		// finished the work or at the repeat guard below, leaves it
		// queued, and the daemon answers it as the next message. Taken
		// first, it was recorded as delivered and never answered. A turn
		// stopped during the step leaves it too: the stop discards it, as
		// a stop discards every queued message. (Found by review.)
		repeatLimit := l.RepeatLimit()
		if !ended && ctx.Err() == nil && (repeatLimit <= 0 || repeats < repeatLimit) {
			resultBlocks = append(resultBlocks, l.takeInjected(sessionID)...)
		}
		l.appendHistory(sessionID, provider.Message{Role: provider.RoleUser, Content: resultBlocks})

		// A tool that was the end of the work. The results are in the
		// history first, so the record and the model's copy both show the
		// call that finished it.
		if ended {
			endTurn(stopReason)
			return nil
		}

		// A model that will not stop.
		//
		// The loop above has exactly one reason to end: the model stops
		// asking for tools. A model that asks for the same tool with the
		// same arguments, forever, is therefore unbounded — and it is not
		// hypothetical, it is what a debate reviewer did after recording
		// its verdict, for a thousand requests, holding the session busy
		// so that everything typed afterwards was injected into a turn
		// that would never finish.
		//
		// Repetition rather than a step count is the signal, because a
		// long turn doing real work is ordinary and must not be cut off.
		// newWork already tracks every (tool, arguments) pair this turn
		// has made; a step that adds none of them is a step that did
		// nothing new, and several in a row is a loop rather than work.
		// Re-running one command after an edit is not caught: the edit is
		// itself new work and resets the count.
		//
		// The ceiling is the daemon's live setting rather than the
		// constant, and zero is off: see config.RepeatLimit for why a
		// person gets to decide. The notice names the calls, because
		// "the same tools with the same arguments" was read as "one call
		// three times" by someone watching a model alternate two reads,
		// and the rule is about steps that add nothing, not about one
		// call.
		toolSteps++
		if agentCfg.Steps > 0 && toolSteps >= agentCfg.Steps {
			l.Store.Append(sessionID, events.TypeError, map[string]any{
				"error": fmt.Sprintf(
					"reached the limit of %d tool-using iterations for agent %q; requesting a text-only response",
					agentCfg.Steps, resolveAgent),
				"recovered": true,
			})
			forceTextOnly = true
		}

		if limit := repeatLimit; limit > 0 && repeats >= limit {
			l.Store.Append(sessionID, events.TypeError, map[string]any{
				"error": fmt.Sprintf(
					"stopped: %d steps in a row only repeated tool calls this turn had already made (%s). "+
						"Nothing new was tried, so the turn was ended rather than left running. "+
						"/repeat-limit changes the ceiling or turns this off.", repeats, describeCalls(lastCalls)),
				"recovered": true,
			})
			endTurn(stopReason)
			return nil
		}
	}
}

// callsNotRun is the tool calls in a reply that the turn will not run, and
// the result each one gets instead. Nothing for a reply that will run its
// calls.
//
// The two cases are the ones the turn below drops: a reply cut off by
// max_tokens, whose last call may be half written, and a reply that came
// after the agent's step limit, when the request offered no tools and the
// server sent calls anyway.
func callsNotRun(toolUses []provider.Block, forceTextOnly bool, stopReason string) ([]provider.Block, string) {
	switch {
	case len(toolUses) == 0:
		return nil, ""
	case forceTextOnly:
		return toolUses, "not run: this agent had reached its limit of tool-using steps for the turn"
	case stopReason == "max_tokens":
		return toolUses, "not run: the reply was cut off at its max_tokens limit, so the arguments may not have arrived whole"
	}
	return nil, ""
}

// withSendableInputs is blocks with the input of each call in calls made
// sendable: "{}" in place of anything that is not JSON. The slice is
// copied, so the reply as it arrived is not changed under anyone else.
func withSendableInputs(blocks, calls []provider.Block) []provider.Block {
	ids := make(map[string]bool, len(calls))
	for _, c := range calls {
		ids[c.ToolUseID] = true
	}
	out := make([]provider.Block, len(blocks))
	copy(out, blocks)
	for i, b := range out {
		if b.Type == provider.BlockToolUse && ids[b.ToolUseID] {
			out[i].ToolInput = sendableInput(b.ToolInput)
		}
	}
	return out
}

func sendableInput(raw json.RawMessage) json.RawMessage {
	return provider.SendableToolInput(raw)
}

// unreadableArguments is the result for a call whose arguments are not a
// JSON object, or "" when they are one, or are nothing at all.
//
// The call is not run. Its arguments cannot be trusted to be what the model
// meant, and guessing at the missing part is how a cut-off shell command
// would run. The model is told what was wrong and how the arguments ended,
// because the history it reads next carries {} in their place: see
// provider.SendableToolInput.
func unreadableArguments(tu provider.Block) string {
	raw := bytes.TrimSpace(tu.ToolInput)
	if len(raw) == 0 || string(raw) == "null" || provider.IsToolInputObject(raw) {
		return ""
	}
	why := "they are JSON, but not an object"
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		why = err.Error()
	}
	tail := string(raw)
	if r := []rune(tail); len(r) > 80 {
		tail = "..." + string(r[len(r)-80:])
	}
	return fmt.Sprintf("not run: the arguments for %s were not a JSON object (%s), so the tool was not called. "+
		"They ended: %s\n\nThis call is kept with {} as its arguments. Call %s again with one complete JSON object.",
		tu.ToolName, why, tail, tu.ToolName)
}

// answerCallsNotRun gives each call a result that says it was not run,
// in the history and in the log, the way runTools answers a call after a
// cancel. The log entry is what lets a restarted daemon rebuild the same
// pair: rehydrateHistory keeps a call only once its tool.end has arrived.
func (l *Loop) answerCallsNotRun(sessionID string, calls []provider.Block, why string) {
	results := make([]provider.Block, 0, len(calls))
	for _, tu := range calls {
		l.Store.Append(sessionID, events.TypeToolEnd, map[string]any{
			"tool_use_id": tu.ToolUseID,
			"content":     why,
			"is_error":    true,
			"input":       string(sendableInput(tu.ToolInput)),
		})
		results = append(results, provider.ToolResultBlock(tu.ToolUseID, why, true))
	}
	l.appendHistory(sessionID, provider.Message{Role: provider.RoleUser, Content: results})
}

func (l *Loop) runTools(ctx context.Context, sessionID string, toolUses []provider.Block, allowedTools []string, window int) (blocks []provider.Block, refused, ended bool) {
	ctx = WithSessionID(ctx, sessionID)
	// Every tool in this turn resolves relative paths, and runs shell
	// commands, in this session's own directory. This is what replaced
	// os.Chdir: the workspace travels with the turn rather than being a
	// property of the process, so a second session working somewhere else
	// is simply a second context.
	ctx = tools.WithWorkingDir(ctx, l.SessionDir(sessionID))
	results := make([]provider.Block, 0, len(toolUses))
	// Images go after every result of the step, not beside their own:
	// Anthropic requires a message's tool results to come first in it.
	// See tools.Result.Images.
	var images []provider.Block
	imageBytes := 0
	for _, tu := range toolUses {
		var res tools.Result
		// A model can ask for several tools in one step, and Esc during the
		// first should not be followed by the other four running anyway.
		// Each still gets a result block, because a tool_use with no
		// tool_result is a history the provider rejects — and this history
		// is what a later /compact or a restart replays.
		if err := ctx.Err(); err != nil {
			res = tools.CancelledResult()
			l.Store.Append(sessionID, events.TypeToolEnd, map[string]any{
				"tool_use_id": tu.ToolUseID,
				"content":     res.Content,
				"is_error":    true,
				"input":       string(tu.ToolInput),
			})
			results = append(results, provider.ToolResultBlock(tu.ToolUseID, res.Content, true))
			continue
		}

		started := time.Now()
		// The name the model asked for, resolved against the roster it was
		// actually shown.
		//
		// Two failures used to arrive here identically and be answered the
		// same unhelpful way: a name that is a decorated form of a real
		// tool ("bash.command" for bash), and a name for a tool this agent
		// genuinely does not have. The first now runs, because the model
		// asked for something that exists and spelled it with a decoration
		// this repository can strip without inventing anything. The second
		// is refused with the roster attached, so the model can pick a
		// real name instead of guessing at the same wrong one — which is
		// what it did, five times in a row, in the transcript that
		// prompted this.
		//
		// Resolution is against NamesFor(allowedTools), never the whole
		// registry: a restricted agent cannot reach a tool it was not
		// offered by misspelling one, because the tool it wants is not in
		// the set being searched.
		name := tu.ToolName
		offered := l.Tools.AllowedNames(allowedTools)
		match, exact, candidates := tools.Nearest(offered, name)
		// Arguments that are not a JSON object are not handed to the tool,
		// and are judged after the name: a call to a tool that does not
		// exist is told so first, rather than told to call it again.
		// Nothing and null are a call with no arguments, and the tool is
		// given {}, which is what the history will say it was given.
		resolved := tu
		if !exact && match != "" {
			resolved.ToolName = match
		}
		why := ""
		if exact || match != "" {
			why = unreadableArguments(resolved)
		}
		input := provider.SendableToolInput(tu.ToolInput)
		switch {
		case why != "":
			name = resolved.ToolName
			res = tools.Result{Content: why, IsError: true}
		case exact:
			res = l.Tools.Call(ctx, name, input, "")
		case match != "":
			// Said, not silent. A call that ran under a different name
			// than the model wrote is a fact the transcript should carry,
			// and a model told which spelling worked stops producing the
			// other one.
			name = match
			res = l.Tools.Call(ctx, match, input, "")
			res.Content = fmt.Sprintf("(there is no tool %q; ran %q, which is what that names. Use %q.)\n\n%s",
				tu.ToolName, match, match, res.Content)
		default:
			res = tools.Result{
				Content: tools.NoSuchTool(offered, tu.ToolName, candidates),
				IsError: true,
			}
		}
		// Timed around the call rather than around the execution, so a
		// tool that spent four minutes waiting on a permission prompt
		// reads as four minutes. That is where the time went.
		l.traceTool(ctx, trace.ID(ctx), sessionID, name, time.Since(started), res.IsError, firstLine(res.Content))
		// A note opened with read_file is a note used, as one opened
		// with memory_read is.
		l.noteMemoryFileRead(ctx, sessionID, name, input, res)
		// Capped here, before it becomes either a stored event or a
		// message — a tool result is the one part of a conversation whose
		// size nobody chose, and one `cat` of a log file could exceed the
		// whole window in a single message. See capToolResult.
		res.Content = capToolResult(res.Content, window)
		attached := takeImages(ctx, &res, &imageBytes)
		images = append(images, attached...)
		endData := map[string]any{
			"tool_use_id": tu.ToolUseID,
			"content":     res.Content,
			"is_error":    res.IsError,
			// input carries this call's arguments (not just its result) —
			// the event log is otherwise the only place a tool_use block's
			// ToolInput would live, and rehydrateHistory needs it to
			// reconstruct the exact message sent to the model after a
			// restart. See rehydrateHistory in loop_rehydrate.go.
			"input": string(tu.ToolInput),
			// And whose material the result carries, with the spans, so
			// the rebuilt history describes the same sources the live
			// one did rather than one anonymous answer.
			"sources": res.Sources,
		}
		// The images, for the same reason as the input: the log is the
		// only place a restart can find them.
		if len(attached) > 0 {
			endData["images"] = eventImages(attached)
		}
		if res.Snapshot != "" {
			endData["snapshot"] = res.Snapshot
		}
		// What a replaced file held, for the clients' diff. Beside the
		// result, never in it: rehydrate rebuilds the model's history from
		// "content" and "input" alone.
		if res.Before != nil {
			endData["before"] = *res.Before
		}
		l.Store.Append(sessionID, events.TypeToolEnd, endData)
		// The result is part of what every later request says, and it
		// is the least trusted text in any of them. Nothing is recorded
		// here: the manifest derives it from the tool_use block this
		// answers, which is in the history the request carries, so the
		// description lasts exactly as long as the text does.
		block := provider.ToolResultBlock(tu.ToolUseID, res.Content, res.IsError)
		// A result carrying somebody else's material says whose and
		// where. No pairing with the tool_use block can recover that:
		// the tool's name says which tool ran, not who wrote the words
		// it came back with.
		for _, src := range res.Sources {
			block.Sources = append(block.Sources, provider.BlockSource{
				ID: "child.result." + src.ID, From: src.From, To: src.To,
			})
		}
		results = append(results, block)
		if res.Refused {
			refused = true
		}
		// A terminal tool ends the turn even when it was one of several
		// called in the same step: the others still ran and still get
		// their result blocks, and the loop stops after this batch rather
		// than asking the model what to do next. See tools.Result.EndsTurn.
		if res.EndsTurn {
			ended = true
		}
	}
	return append(results, images...), refused, ended
}

// firstLine is a tool result cut down to something a log line can carry:
// the first line, capped. The full result is in the session log; what a
// trace needs is enough to recognise which call this was.
