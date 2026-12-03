package conversation

import (
	"context"
	"strings"
	"time"

	appbilling "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/billing"
	domainbilling "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/billing"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/llm"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/background"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/tokenestimate"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

func reasoningPayload(delta *llm.ReasoningDelta) *tracePayload {
	if delta == nil {
		return nil
	}
	payload := &tracePayload{Reasoning: &traceReasoning{EventType: delta.EventType, ItemID: delta.ItemID, Status: delta.Status}}
	if strings.TrimSpace(delta.Signature) != "" {
		payload.Reasoning.Signature = strings.TrimSpace(delta.Signature)
	}
	if strings.TrimSpace(delta.EncryptedContent) != "" {
		payload.Reasoning.EncryptedContent = strings.TrimSpace(delta.EncryptedContent)
	}
	return payload
}

// authorizeBasicServiceUsage 为标题、标签和压缩等内部模型调用分配独立预算。
func (s *Service) authorizeBasicServiceUsage(ctx context.Context, userID uint, platformModelName string, serviceCode string) (*domainbilling.UsageAuthorization, error) {
	if s.billingSvc == nil {
		return &domainbilling.UsageAuthorization{Mode: "self"}, nil
	}
	refNo := "basic_" + strings.TrimSpace(serviceCode) + "_" + uuid.NewString()
	return s.billingSvc.AuthorizeUsage(ctx, userID, platformModelName, refNo)
}

// releaseBasicServiceUsageAuthorization 释放未产生可计费用量的内部调用预算。
func (s *Service) releaseBasicServiceUsageAuthorization(ctx context.Context, authorization *domainbilling.UsageAuthorization) error {
	if s.billingSvc == nil || authorization == nil {
		return nil
	}
	return s.billingSvc.ReleaseUsageAuthorization(ctx, authorization)
}

type basicServiceUsageInput struct {
	Authorization     *domainbilling.UsageAuthorization
	UserID            uint
	ConversationID    uint
	ServiceCode       string
	ServiceName       string
	PlatformModelName string
	RoutedBindingCode string
	ProviderProtocol  string
	UpstreamName      string
	UpstreamModelName string
	CacheTimeout      string
	Usage             llm.Usage
	FallbackMessages  []llm.Message
	FallbackOutput    string
	LatencyMS         int64
}

func (s *Service) recordBasicServiceUsage(ctx context.Context, input basicServiceUsageInput) error {
	if s.billingSvc == nil || input.UserID == 0 || input.ConversationID == 0 || strings.TrimSpace(input.PlatformModelName) == "" {
		return nil
	}
	billingCtx, cancel := background.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// 基础服务常与主对话共享系统前缀，提示词全部命中缓存时非缓存输入为 0 是合法观测值，
	// 只有上游完全没上报输入侧用量才用预估补齐。
	inputTokens := input.Usage.InputTokens
	if !input.Usage.HasObservedInput() {
		inputTokens = estimatePromptTokens(input.FallbackMessages)
	}
	outputTokens := input.Usage.OutputTokens
	if outputTokens <= 0 {
		outputTokens = tokenestimate.Estimate(input.FallbackOutput)
	}
	item := appbilling.ServiceUsageInput{
		ServiceCode:        strings.TrimSpace(input.ServiceCode),
		ServiceName:        strings.TrimSpace(input.ServiceName),
		PlatformModelName:  strings.TrimSpace(input.PlatformModelName),
		UpstreamModelName:  strings.TrimSpace(input.UpstreamModelName),
		ProviderProtocol:   strings.TrimSpace(input.ProviderProtocol),
		CacheTimeout:       input.CacheTimeout,
		UsageSpeed:         strings.TrimSpace(input.Usage.Speed),
		UsageServiceTier:   strings.TrimSpace(input.Usage.ServiceTier),
		InputTokens:        inputTokens,
		CacheReadTokens:    input.Usage.CacheReadTokens,
		CacheWriteTokens:   input.Usage.CacheWriteTokens,
		CacheWrite5mTokens: input.Usage.CacheWrite5mTokens,
		CacheWrite1hTokens: input.Usage.CacheWrite1hTokens,
		OutputTokens:       outputTokens,
		ReasoningTokens:    input.Usage.ReasoningTokens,
		CallCount:          1,
	}
	pricingInput := appbilling.UsagePricingInput{
		Authorization:      input.Authorization,
		UserID:             input.UserID,
		ConversationID:     input.ConversationID,
		PlatformModelName:  item.PlatformModelName,
		RoutedBindingCode:  strings.TrimSpace(input.RoutedBindingCode),
		ProviderProtocol:   item.ProviderProtocol,
		UpstreamName:       strings.TrimSpace(input.UpstreamName),
		UpstreamModelName:  strings.TrimSpace(input.UpstreamModelName),
		CacheTimeout:       item.CacheTimeout,
		UsageSpeed:         strings.TrimSpace(input.Usage.Speed),
		UsageServiceTier:   strings.TrimSpace(input.Usage.ServiceTier),
		ServiceOnly:        true,
		InputTokens:        item.InputTokens,
		CacheReadTokens:    item.CacheReadTokens,
		CacheWriteTokens:   item.CacheWriteTokens,
		CacheWrite5mTokens: item.CacheWrite5mTokens,
		CacheWrite1hTokens: item.CacheWrite1hTokens,
		OutputTokens:       item.OutputTokens,
		ReasoningTokens:    item.ReasoningTokens,
		CallCount:          item.CallCount,
		LatencyMS:          input.LatencyMS,
		ServiceItems:       []appbilling.ServiceUsageInput{item},
		RawUsageJSON:       input.Usage.RawUsageJSON,
	}
	var ledger *domainbilling.UsageLedger
	err := retryUsageBillingOperation(billingCtx, func() error {
		var buildErr error
		ledger, buildErr = s.billingSvc.BuildUsageLedger(billingCtx, pricingInput)
		return buildErr
	})
	if err != nil {
		err = s.markUsageAuthorizationForReconciliation(billingCtx, input.Authorization, "basic_build_usage_failed", err)
		if s.logger != nil {
			s.logger.Warn("basic_service_usage_build_failed",
				zap.Uint("user_id", input.UserID),
				zap.Uint("conversation_id", input.ConversationID),
				zap.String("service", item.ServiceCode),
				zap.String("model", item.PlatformModelName),
				zap.Error(err),
			)
		}
		return err
	}
	if err := s.recordUsageWithRetry(billingCtx, ledger, input.Authorization); err != nil {
		err = s.markUsageAuthorizationForReconciliation(billingCtx, input.Authorization, "basic_settle_usage_failed", err)
		if s.logger != nil {
			s.logger.Warn("basic_service_usage_record_failed",
				zap.Uint("user_id", input.UserID),
				zap.Uint("conversation_id", input.ConversationID),
				zap.String("service", item.ServiceCode),
				zap.String("model", item.PlatformModelName),
				zap.Error(err),
			)
		}
		return err
	}
	return nil
}
