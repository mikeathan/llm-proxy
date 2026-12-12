// tool_exec_plan.go — the execution plan: its types, the plan-generation strategy and the plan reader.
// Moved out of tool_exec.go unchanged (same package).
package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"llm-proxy/internal/core"
	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/logging"
)

type ExecutionPlan struct {
	Description string          `json:"description"`
	Steps       []ExecutionStep `json:"steps"`
}

type ExecutionStep struct {
	ToolName    string                 `json:"tool"`
	Description string                 `json:"description"`
	Input       string                 `json:"input,omitempty"`
	Parameters  map[string]interface{} `json:"args,omitempty"`
}

type ExecutionPlanStrategy struct {
	llm    proxy.Client
	tools  []proxy.Tool
	logger logging.Logger

	// applyRequest applies per-model request config (temperature + reasoning
	// wire params) to the plan-generation request so it matches normal turns.
	applyRequest func(req *proxy.ChatRequest)
	// onReasoning relays plan-generation reasoning deltas to the UI.
	onReasoning func(reasoning string)
	// onLifecycle relays plan-generation liveness events (still_thinking).
	onLifecycle func(phase string, extra map[string]any)
}

// ExecutionPlanStrategyOption configures an ExecutionPlanStrategy. The hooks
// keep the strategy decoupled from Agent internals — session wiring binds them
// to the shared primitives (Agent.applyRequestConfig, notify).
type ExecutionPlanStrategyOption func(*ExecutionPlanStrategy)

// withApplyRequest binds the shared per-model request-config application so
// plan generation sends the same temperature and reasoning wire params as
// normal turns (single source of truth: Agent.applyRequestConfig).
func withApplyRequest(fn func(req *proxy.ChatRequest)) ExecutionPlanStrategyOption {
	return func(s *ExecutionPlanStrategy) { s.applyRequest = fn }
}

// withOnReasoning binds a reasoning-delta relay (Agent.notify(EventReasoning)).
func withOnReasoning(fn func(reasoning string)) ExecutionPlanStrategyOption {
	return func(s *ExecutionPlanStrategy) { s.onReasoning = fn }
}

// withOnLifecycle binds a lifecycle relay (Agent.notifyLifecycle) used by the
// plan-gen liveness heartbeat (still_thinking).
func withOnLifecycle(fn func(phase string, extra map[string]any)) ExecutionPlanStrategyOption {
	return func(s *ExecutionPlanStrategy) { s.onLifecycle = fn }
}

func NewExecutionPlanStrategy(llm proxy.Client, tools []proxy.Tool, logger logging.Logger, opts ...ExecutionPlanStrategyOption) *ExecutionPlanStrategy {
	s := &ExecutionPlanStrategy{llm: llm, tools: tools, logger: logger}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *ExecutionPlanStrategy) Generate(ctx context.Context, task string) (*ExecutionPlan, error) {
	s.logger.Debug("generating execution plan", "tools", len(s.tools), "task_len", len(task))

	toolInfos := toolInfosFromTools(s.tools)
	userPrompt := prompts.BuildExecutionPlanPrompt(toolInfos, task)

	req := proxy.ChatRequest{
		Messages: []proxy.Message{
			{Role: proxy.SystemRole, Content: prompts.ExecutionPlanSystemPrompt},
			{Role: proxy.UserRole, Content: userPrompt},
		},
		MaxTokens: planGenMaxTokens,
	}
	if s.applyRequest != nil {
		s.applyRequest(&req)
	}

	content, err := s.generatePlanContent(ctx, req)
	if err != nil {
		return nil, err
	}
	plan, err := parsePlanContent(content)
	if err != nil {
		s.logger.Info("plan parse failed", "error", err, "raw_length", len(content))
		return nil, fmt.Errorf("plan parse failed: %w", err)
	}

	s.logger.Debug("execution plan generated", "steps", len(plan.Steps), "description", plan.Description)
	return plan, nil
}

// generatePlanContent runs the plan-generation LLM call, streaming first with a
// non-streaming Chat fallback when the provider cannot stream (mirrors
// computeNextResponse's streaming→non-streaming fallback). Returns the raw
// plan JSON text. Mid-stream errors are returned, not retried — matching
// processStream semantics.
func (s *ExecutionPlanStrategy) generatePlanContent(ctx context.Context, req proxy.ChatRequest) (string, error) {
	ch, streamErr := s.llm.Stream(ctx, req)
	if streamErr != nil {
		// User cancel — bail out, do not fall back to a retry path.
		if isUserCanceled(streamErr) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			return "", streamErr
		}
		s.logger.Info("plan generation streaming unavailable, falling back to non-streaming", "error", streamErr)
		return s.planContentViaChat(ctx, req)
	}

	var content, reasoning strings.Builder
	streamStart := time.Now()

	// Liveness heartbeat: emits still_thinking only while the plan-gen stream
	// is silent (no content/reasoning advanced since the last tick), so the UI
	// never shows a dead bubble during a long planning TTFT. Same emit
	// semantics as processStream.
	hb := core.NewHeartbeat()
	hb.Start(ctx, streamHeartbeatInterval)
	defer hb.Stop()
	var lastTickContent, lastTickReasoning int

	// Reasoning relay: full-snapshot + coalesce + dedupe, matching
	// processStream's notify semantics — the UI replaces the live reasoning
	// inset, never appends, and the bus stays quiet between coalesce ticks.
	// The snapshot is only re-taken when the reasoning text actually grew, so
	// the pure-content phase never re-copies or re-compares the (possibly
	// large) static reasoning string on every chunk.
	var pendingReasoning, lastEmittedReasoning string
	var lastPendingLen int
	var lastNotifyAt time.Time
	flushPendingReasoning := func() {
		if pendingReasoning != "" && pendingReasoning != lastEmittedReasoning && s.onReasoning != nil {
			s.onReasoning(pendingReasoning)
			lastEmittedReasoning = pendingReasoning
		}
		pendingReasoning = ""
		lastNotifyAt = time.Now()
	}
	defer flushPendingReasoning()

	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-hb.C:
			contentLen, reasoningLen := content.Len(), reasoning.Len()
			if contentLen == lastTickContent && reasoningLen == lastTickReasoning && s.onLifecycle != nil {
				s.onLifecycle(PhaseStillThinking, map[string]any{
					"elapsed": time.Since(streamStart).Round(time.Second).String(),
				})
			}
			lastTickContent, lastTickReasoning = contentLen, reasoningLen
		case resp, ok := <-ch:
			if !ok {
				return content.String(), nil
			}
			if len(resp.Choices) == 0 {
				continue
			}
			choice := resp.Choices[0]
			// Resolve content/reasoning with the shared Delta→Message field
			// semantics (same source as processStream).
			chunk := resolveStreamChunk(choice)

			if chunk.Content != "" {
				content.WriteString(chunk.Content)
			}
			if chunk.ReasoningContent != "" {
				reasoning.WriteString(chunk.ReasoningContent)
			}
			if chunk.Reasoning != "" {
				reasoning.WriteString(chunk.Reasoning)
			}
			// Join multi-part reasoning details with "\n" like
			// Message.ExtractReasoning does for the turn loop.
			for _, d := range chunk.ReasoningDetails {
				if d.Text == "" {
					continue
				}
				if reasoning.Len() > 0 {
					reasoning.WriteString("\n")
				}
				reasoning.WriteString(d.Text)
			}
			if reasoning.Len() > lastPendingLen {
				lastPendingLen = reasoning.Len()
				pendingReasoning = reasoning.String()
			}

			if time.Since(lastNotifyAt) >= streamNotifyCoalesceInterval {
				flushPendingReasoning()
			}
		}
	}
}

// planContentViaChat is the non-streaming plan-generation path used when the
// provider cannot stream (SSE-less providers / stream-start failure).
func (s *ExecutionPlanStrategy) planContentViaChat(ctx context.Context, req proxy.ChatRequest) (string, error) {
	resp, err := s.llm.Chat(ctx, req)
	if err != nil {
		s.logger.Info("plan generation LLM call failed", "error", err)
		return "", fmt.Errorf("plan generation failed: %w", err)
	}

	if len(resp.Choices) == 0 {
		s.logger.Info("plan generation returned no choices")
		return "", fmt.Errorf("plan generation returned no choices")
	}

	return resp.Choices[0].Message.Content, nil
}

// parsePlanContent parses the raw plan-generation output into an
// ExecutionPlan. Shared by the streaming and non-streaming plan paths so the
// fence-stripping + unmarshal logic exists exactly once.
func parsePlanContent(content string) (*ExecutionPlan, error) {
	if strings.HasPrefix(content, "```") {
		content = strings.TrimPrefix(content, "```json")
		content = strings.TrimPrefix(content, "```")
		if idx := strings.LastIndex(content, "```"); idx >= 0 {
			content = content[:idx]
		}
		content = strings.TrimSpace(content)
	}

	var plan ExecutionPlan
	if err := json.Unmarshal([]byte(content), &plan); err != nil {
		return nil, err
	}

	if len(plan.Steps) == 0 {
		return nil, fmt.Errorf("plan has no steps")
	}
	return &plan, nil
}
