// Package agent is the "think" step: Claude with booking tools, streaming
// text out as it is generated so speech can start before the reply is done.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// Config selects the model. Defaults favour phone-call latency.
type Config struct {
	Model     string // default claude-haiku-5-5
	Effort    string // low | medium | high; default low
	MaxTokens int64  // default 4096 (covers thinking + a short spoken reply)
}

func (c Config) withDefaults() Config {
	if c.Model == "" {
		c.Model = "claude-haiku-5-5"
	}
	if c.Effort == "" {
		c.Effort = "low"
	}
	if c.MaxTokens == 0 {
		c.MaxTokens = 4096
	}
	return c
}

const maxToolRounds = 6

// Brain is shared across calls.
type Brain struct {
	client anthropic.Client
	cfg    Config
	log    *slog.Logger
}

// NewBrain creates a brain. The client reads ANTHROPIC_API_KEY by default.
func NewBrain(client anthropic.Client, cfg Config, log *slog.Logger) *Brain {
	return &Brain{client: client, cfg: cfg.withDefaults(), log: log}
}

// Session is one conversation (one phone call). Not safe for concurrent Respond calls.
type Session struct {
	brain   *Brain
	tools   *Toolbox
	system  []anthropic.TextBlockParam
	history []anthropic.MessageParam
}

// NewSession starts a conversation. businessPrompt is cached across calls;
// callPrompt holds per-call context.
func (b *Brain) NewSession(tools *Toolbox, businessPrompt, callPrompt string) *Session {
	return &Session{
		brain: b,
		tools: tools,
		system: []anthropic.TextBlockParam{
			{Text: businessPrompt, CacheControl: anthropic.NewCacheControlEphemeralParam()},
			{Text: callPrompt},
		},
	}
}

// Handlers receive streaming output from a turn.
type Handlers struct {
	OnText     func(delta string)    // spoken text as it streams
	OnToolCall func(name string)     // e.g. play a filler phrase
	OnTurnDone func(stats TurnStats) // latency metrics
}

// TurnStats records latency for observability.
type TurnStats struct {
	FirstText time.Duration
	Total     time.Duration
	ToolCalls int
	Rounds    int
}

// Respond runs one caller turn: model -> tools -> model ... until a spoken reply.
// On error or cancellation (barge-in) the turn is rolled back from history so
// the conversation stays valid; tool side effects are idempotent.
func (s *Session) Respond(ctx context.Context, userText string, h Handlers) (err error) {
	start := time.Now()
	stats := TurnStats{}
	mark := len(s.history)
	defer func() {
		if err != nil {
			s.history = s.history[:mark]
		}
		stats.Total = time.Since(start)
		if h.OnTurnDone != nil {
			h.OnTurnDone(stats)
		}
	}()

	s.history = append(s.history, anthropic.NewUserMessage(anthropic.NewTextBlock(userText)))
	cfg := s.brain.cfg

	for stats.Rounds < maxToolRounds {
		stats.Rounds++
		stream := s.brain.client.Messages.NewStreaming(ctx, anthropic.MessageNewParams{
			Model:        cfg.Model,
			MaxTokens:    cfg.MaxTokens,
			System:       s.system,
			Messages:     s.history,
			Tools:        s.tools.Params(),
			OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffort(cfg.Effort)},
		})
		msg := anthropic.Message{}
		for stream.Next() {
			ev := stream.Current()
			if err := msg.Accumulate(ev); err != nil {
				return fmt.Errorf("accumulate: %w", err)
			}
			if d, ok := ev.AsAny().(anthropic.ContentBlockDeltaEvent); ok {
				if td, ok := d.Delta.AsAny().(anthropic.TextDelta); ok && td.Text != "" {
					if stats.FirstText == 0 {
						stats.FirstText = time.Since(start)
					}
					if h.OnText != nil {
						h.OnText(td.Text)
					}
				}
			}
		}
		if err := stream.Err(); err != nil {
			return fmt.Errorf("claude stream: %w", err)
		}
		s.history = append(s.history, msg.ToParam())

		switch msg.StopReason {
		case anthropic.StopReasonToolUse:
			var results []anthropic.ContentBlockParamUnion
			for _, block := range msg.Content {
				tu, ok := block.AsAny().(anthropic.ToolUseBlock)
				if !ok {
					continue
				}
				stats.ToolCalls++
				if h.OnToolCall != nil {
					h.OnToolCall(tu.Name)
				}
				out, isErr := s.tools.Call(ctx, tu.Name, json.RawMessage(tu.JSON.Input.Raw()))
				s.brain.log.Info("agent.tool", "tool", tu.Name, "error", isErr)
				results = append(results, anthropic.NewToolResultBlock(tu.ID, out, isErr))
			}
			s.history = append(s.history, anthropic.NewUserMessage(results...))
		case anthropic.StopReasonRefusal:
			if h.OnText != nil {
				h.OnText("I'm sorry, I can't help with that on this call.")
			}
			return nil
		case anthropic.StopReasonMaxTokens:
			s.brain.log.Warn("agent.max_tokens", "model", cfg.Model)
			return nil
		default:
			return nil
		}
	}
	return errors.New("agent: too many tool rounds")
}
