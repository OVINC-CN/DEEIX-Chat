package conversation

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/channel"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/llm"
)

type temporaryGenerationResult struct {
	Output            *llm.GenerateOutput
	Usage             llm.Usage
	FirstTokenLatency int64
	// LLMCallCount 是成功返回的上游 LLM 调用数，供按次计费结算。
	LLMCallCount int
}

type temporaryGenerationInput struct {
	Request       TemporaryChatInput
	Route         *channel.ResolvedRoute
	RouteConfig   llm.RouteConfig
	InitialInput  llm.GenerateInput
	TraceRecorder *messageTraceRecorder
	StartedAt     time.Time
	OnDelta       func(string) error
}

func (s *Service) runTemporaryGeneration(ctx context.Context, input temporaryGenerationInput) (temporaryGenerationResult, error) {
	traceRecorder := input.TraceRecorder
	var firstTokenLatency int64
	var callText strings.Builder
	var observedUsage llm.Usage
	output, err := s.llmClient.GenerateStream(ctx, input.RouteConfig, enforceTemporaryGenerateInput(input.InitialInput), func(event llm.GenerateStreamEvent) error {
		if event.Usage != (llm.Usage{}) {
			observedUsage = event.Usage
			if emitErr := emitLLMUsageEvent(input.Request.OnEvent, observedUsage); emitErr != nil {
				return emitErr
			}
		}
		if traceRecorder != nil && event.Reasoning != nil && event.Reasoning.Text != "" {
			traceRecorder.appendUpstreamReasoning(event.Reasoning.Kind, event.Reasoning.Text, reasoningPayload(event.Reasoning))
			if strings.EqualFold(strings.TrimSpace(event.Reasoning.Status), "completed") {
				traceRecorder.completeUpstreamThink()
			}
		}
		if event.Delta == "" {
			return nil
		}
		if firstTokenLatency == 0 {
			firstTokenLatency = time.Since(input.StartedAt).Milliseconds()
		}
		if traceRecorder != nil {
			traceRecorder.completeProcess()
			traceRecorder.completeUpstreamThink()
		}
		callText.WriteString(event.Delta)
		if input.OnDelta != nil {
			return input.OnDelta(event.Delta)
		}
		return nil
	})
	if output == nil {
		output = &llm.GenerateOutput{}
	}
	if output.Text == "" {
		output.Text = callText.String()
	}
	if output.Usage == (llm.Usage{}) {
		output.Usage = observedUsage
	}
	result := temporaryGenerationResult{Output: output, Usage: output.Usage, FirstTokenLatency: firstTokenLatency}
	if err != nil {
		if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			s.routeResolver.MarkRouteFailure(ctx, input.Route, err)
		}
		return result, err
	}
	s.routeResolver.MarkRouteSuccess(ctx, input.Route)
	result.LLMCallCount = 1
	return result, nil
}
