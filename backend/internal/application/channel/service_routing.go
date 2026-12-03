package channel

import (
	"context"
	"errors"
	"io"
	"math/rand"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	domainchannel "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/channel"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/llm"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/background"
	"go.uber.org/zap"
)

const routeBookkeepingTimeout = 5 * time.Second

// ---------------------------------------------------------------------------
// 路由解析：权重随机负载均衡
// ---------------------------------------------------------------------------

// ResolveRoute 解析模型路由，应用权重随机负载均衡。
func (s *Service) ResolveRoute(ctx context.Context, input ResolveRouteInput) (*ResolvedRoute, error) {
	platformModelName, err := normalizePlatformModelName(input.PlatformModelName)
	if err != nil {
		return nil, ErrModelNotFound
	}
	platformModel, err := s.repo.GetActiveModelByName(ctx, platformModelName)
	if err != nil {
		return nil, err
	}
	if !routeScopeAllowsModelAccess(input.Scope, platformModel.AccessScope) {
		return nil, ErrModelAccessDenied
	}

	rows, err := s.repo.ListActiveRoutesByModel(ctx, platformModelName)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrRouteNotFound
	}

	excludedRouteIDs := makeRouteIDSet(input.ExcludedRouteIDs)
	available := make([]repository.ChannelUpstreamRouteRow, 0, len(rows))
	for _, row := range rows {
		if _, excluded := excludedRouteIDs[row.RouteID]; excluded {
			continue
		}
		if !IsRouteAllowedForTask(input.TaskType, row.ModelKindsJSON, row.Protocol) {
			continue
		}
		available = append(available, row)
	}
	if len(available) == 0 {
		return nil, ErrAllRoutesUnavailable
	}

	var shortestRateLimitBackoff time.Duration
	for start := 0; start < len(available); {
		priority := available[start].RoutePriority
		group := make([]routeCandidate, 0, 4)

		for start < len(available) && available[start].RoutePriority == priority {
			row := available[start]
			start++

			if row.UpstreamModelID == 0 || strings.TrimSpace(row.BindingCode) == "" || strings.TrimSpace(row.UpstreamModelName) == "" {
				continue
			}
			if !llm.IsImplementedAdapter(row.Protocol) {
				continue
			}
			if err := s.validateUpstreamBaseURL(row.BaseURL); err != nil {
				s.warn("unsafe_upstream_base_url_skipped", zap.Uint("upstream_id", row.UpstreamID), zap.Error(err))
				continue
			}
			if remaining := s.routeRateLimitBackoff(ctx, row.UpstreamID, row.RouteID); remaining > 0 {
				if shortestRateLimitBackoff == 0 || remaining < shortestRateLimitBackoff {
					shortestRateLimitBackoff = remaining
				}
				continue
			}

			keyCfg, keyErr := s.parseAPIKeysConfig(row.APIKeysEnc)
			if keyErr != nil {
				continue
			}
			apiKey, keyErr := s.selectAPIKey(ctx, row.UpstreamID, keyCfg)
			if keyErr != nil {
				continue
			}
			group = append(group, routeCandidate{row: row, apiKey: apiKey})
		}

		if len(group) == 0 {
			continue
		}

		selected := weightedRandomCandidate(group)
		resolved := buildResolvedRoute(selected.row, selected.apiKey)
		resolved.CatalogReasoning = s.catalogReasoningForRoute(resolved)
		resolved.CatalogInputModalities = s.catalogInputModalitiesForRoute(resolved)
		return resolved, nil
	}

	if shortestRateLimitBackoff > 0 {
		return nil, &RoutesRateLimitedError{RetryAfter: shortestRateLimitBackoff}
	}
	return nil, ErrAllRoutesUnavailable
}

func makeRouteIDSet(routeIDs []uint) map[uint]struct{} {
	if len(routeIDs) == 0 {
		return nil
	}
	result := make(map[uint]struct{}, len(routeIDs))
	for _, routeID := range routeIDs {
		if routeID != 0 {
			result[routeID] = struct{}{}
		}
	}
	return result
}

func normalizeRouteScope(raw string) string {
	switch strings.TrimSpace(strings.ToLower(raw)) {
	case RouteScopeInternal:
		return RouteScopeInternal
	default:
		return RouteScopeUser
	}
}

func routeScopeAllowsModelAccess(routeScope string, modelAccessScope string) bool {
	if normalizeRouteScope(routeScope) == RouteScopeInternal {
		return true
	}
	return normalizeModelAccessScopeValue(modelAccessScope) == ModelAccessScopePublic
}

// MarkRouteSuccess 标记上游调用成功，清除限流退避。
func (s *Service) MarkRouteSuccess(ctx context.Context, route *ResolvedRoute) {
	if route == nil || route.UpstreamID == 0 || s.cache == nil {
		return
	}
	metaCtx, cancel := background.WithTimeout(ctx, routeBookkeepingTimeout)
	defer cancel()
	if err := s.cache.ClearRateLimitBackoff(metaCtx, route.UpstreamID, route.RouteID); err != nil {
		s.warn("clear_route_rate_limit_backoff_failed",
			zap.Uint("upstream_id", route.UpstreamID),
			zap.Uint("route_id", route.RouteID),
			zap.Error(err),
		)
	}
}

// MarkRouteFailure 标记上游调用失败，遇到限流时记录退避时间。
func (s *Service) MarkRouteFailure(ctx context.Context, route *ResolvedRoute, cause error) {
	if route == nil || route.UpstreamID == 0 || s.cache == nil || errors.Is(cause, context.Canceled) || !isRateLimitFailure(cause) {
		return
	}

	metaCtx, cancel := background.WithTimeout(ctx, routeBookkeepingTimeout)
	defer cancel()
	s.recordRateLimitBackoff(metaCtx, route, cause)
}

func (s *Service) routeRateLimitBackoff(ctx context.Context, upstreamID uint, routeID uint) time.Duration {
	if s.cache == nil || upstreamID == 0 || routeID == 0 {
		return 0
	}
	remaining, err := s.cache.GetRateLimitBackoff(ctx, upstreamID, routeID)
	if err != nil {
		s.warn("get_route_rate_limit_backoff_failed",
			zap.Uint("upstream_id", upstreamID),
			zap.Uint("route_id", routeID),
			zap.Error(err),
		)
		return 0
	}
	return remaining
}

// ---------------------------------------------------------------------------
// 路由构造辅助
// ---------------------------------------------------------------------------

func buildResolvedRoute(row repository.ChannelUpstreamRouteRow, apiKey string) *ResolvedRoute {
	route := &ResolvedRoute{
		RouteID:                         row.RouteID,
		PlatformModelID:                 row.PlatformModelID,
		PlatformModelName:               strings.TrimSpace(row.PlatformModelName),
		UpstreamModelID:                 row.UpstreamModelID,
		UpstreamID:                      row.UpstreamID,
		UpstreamName:                    strings.TrimSpace(row.UpstreamName),
		BindingCode:                     strings.TrimSpace(row.BindingCode),
		Protocol:                        row.Protocol,
		BaseURL:                         strings.TrimSpace(row.BaseURL),
		APIKey:                          apiKey,
		ConnectTimeoutMS:                row.ConnectTimeoutMS,
		ReadTimeoutMS:                   row.ReadTimeoutMS,
		StreamIdleTimeoutMS:             row.StreamIdleTimeoutMS,
		HeadersJSON:                     mergeHeaderJSON(row.HeadersJSON, row.RouteHeadersJSON),
		ModelVendor:                     strings.TrimSpace(row.ModelVendor),
		ModelIcon:                       strings.TrimSpace(row.ModelIcon),
		ModelCapabilitiesJSON:           strings.TrimSpace(row.ModelCapabilitiesJSON),
		ModelSystemPrompt:               strings.TrimSpace(row.ModelSystemPrompt),
		UpstreamModel:                   strings.TrimSpace(row.UpstreamModelName),
		ReasoningContentPassback:        reasoningContentPassbackRequired(row.Protocol, row.ModelVendor, row.PlatformModelName, row.UpstreamModelName, row.UpstreamName),
		ReasoningPassbackRequestOptions: reasoningPassbackRequestOptions(row.Protocol, row.ModelVendor, row.PlatformModelName, row.UpstreamModelName, row.UpstreamName),
	}
	return route
}

func weightedRandomCandidate(rows []routeCandidate) *routeCandidate {
	if len(rows) == 0 {
		return nil
	}
	totalWeight := 0
	for _, row := range rows {
		w := row.row.Weight
		if w <= 0 {
			w = 100
		}
		totalWeight += w
	}
	if totalWeight <= 0 {
		idx := rand.Intn(len(rows))
		return &rows[idx]
	}
	r := rand.Intn(totalWeight)
	cumulative := 0
	for i, row := range rows {
		w := row.row.Weight
		if w <= 0 {
			w = 100
		}
		cumulative += w
		if r < cumulative {
			return &rows[i]
		}
	}
	return &rows[len(rows)-1]
}

// ---------------------------------------------------------------------------
// 多密钥选择
// ---------------------------------------------------------------------------

// selectAPIKey 从路由的 APIKeysConfig 中按策略选取一个可用 API 密钥。
func (s *Service) selectAPIKey(ctx context.Context, upstreamID uint, cfg domainchannel.APIKeysConfig) (string, error) {
	if len(cfg.Keys) == 0 {
		return "", ErrNoActiveKey
	}
	return s.pickActiveKey(ctx, upstreamID, cfg.Keys, cfg.Strategy)
}

// pickActiveKey 从有效密钥列表中按策略选取一个密钥。
func (s *Service) pickActiveKey(ctx context.Context, upstreamID uint, entries []domainchannel.APIKey, strategy string) (string, error) {
	active := make([]domainchannel.APIKey, 0, len(entries))
	for _, e := range entries {
		if (e.Status == "" || e.Status == "active") && strings.TrimSpace(e.Key) != "" {
			active = append(active, e)
		}
	}
	if len(active) == 0 {
		return "", ErrNoActiveKey
	}

	switch strings.TrimSpace(strategy) {
	case "failover":
		return active[0].Key, nil
	case "round_robin":
		idx := s.nextAPIKeyIndex(ctx, upstreamID)
		return active[int(idx%uint64(len(active)))].Key, nil
	default:
		return active[rand.Intn(len(active))].Key, nil
	}
}

func (s *Service) nextAPIKeyIndex(ctx context.Context, upstreamID uint) uint64 {
	if upstreamID == 0 {
		return uint64(rand.Intn(1024))
	}
	if s.cache != nil {
		if idx, ok := s.cache.IncrAPIKeyCounter(ctx, upstreamID); ok {
			return uint64(idx)
		}
	}
	return s.nextLocalAPIKeyIndex(upstreamID)
}

func (s *Service) nextLocalAPIKeyIndex(upstreamID uint) uint64 {
	counter, _ := s.localAPIKeyCounters.LoadOrStore(upstreamID, &atomic.Uint64{})
	return counter.(*atomic.Uint64).Add(1) - 1
}

// ---------------------------------------------------------------------------
// 失败分类
// ---------------------------------------------------------------------------

func isRateLimitFailure(cause error) bool {
	var upstreamErr *llm.UpstreamError
	return errors.As(cause, &upstreamErr) && upstreamErr.StatusCode == 429
}

// ShouldFailoverRoute 报告请求能否在其他路由上重试。
// 校验、授权、计费及调用方取消类错误
// 必须保留在原请求路径上。
func ShouldFailoverRoute(cause error) bool {
	if cause == nil || errors.Is(cause, context.Canceled) || llm.RequestWasAccepted(cause) {
		return false
	}

	var upstreamErr *llm.UpstreamError
	if errors.As(cause, &upstreamErr) {
		return upstreamErr.StatusCode == http.StatusRequestTimeout ||
			upstreamErr.StatusCode == http.StatusTooManyRequests ||
			upstreamErr.StatusCode >= http.StatusInternalServerError
	}
	if errors.Is(cause, context.DeadlineExceeded) || errors.Is(cause, io.EOF) || errors.Is(cause, io.ErrUnexpectedEOF) {
		return true
	}
	var networkErr net.Error
	return errors.As(cause, &networkErr)
}

func (s *Service) recordRateLimitBackoff(ctx context.Context, route *ResolvedRoute, cause error) {
	if s.cache == nil || route == nil || route.UpstreamID == 0 || route.RouteID == 0 {
		return
	}
	defaults := s.loadRateLimitDefaults(ctx)
	if err := s.cache.RecordRateLimitBackoff(ctx, repository.RateLimitBackoffParams{
		UpstreamID:        route.UpstreamID,
		RouteID:           route.RouteID,
		BackoffBaseSec:    defaults.BackoffBaseSec,
		BackoffMaxSec:     defaults.BackoffMaxSec,
		BackoffMultiplier: defaults.BackoffMultiplier,
		RetryAfterSec:     upstreamRetryAfterSeconds(cause, time.Now()),
	}); err != nil {
		s.warn("record_rate_limit_backoff_failed",
			zap.Uint("upstream_id", route.UpstreamID),
			zap.Uint("route_id", route.RouteID),
			zap.Error(err),
		)
	}
}

func upstreamRetryAfterSeconds(cause error, now time.Time) int {
	var upstreamErr *llm.UpstreamError
	if !errors.As(cause, &upstreamErr) || upstreamErr.Debug == nil {
		return 0
	}
	raw := ""
	for key, value := range upstreamErr.Debug.Response.Headers {
		if strings.EqualFold(strings.TrimSpace(key), "Retry-After") {
			raw = strings.TrimSpace(value)
			break
		}
	}
	if raw == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(raw); err == nil {
		return max(seconds, 0)
	}
	retryAt, err := http.ParseTime(raw)
	if err != nil || !retryAt.After(now) {
		return 0
	}
	remaining := retryAt.Sub(now)
	return int((remaining + time.Second - 1) / time.Second)
}

// loadRateLimitDefaults 从 repository 读取限流退避默认参数（含默认值）。
func (s *Service) loadRateLimitDefaults(ctx context.Context) domainchannel.RateLimitDefaults {
	cfg, err := s.repo.GetRateLimitDefaults(ctx)
	if err != nil {
		s.warn("load_rate_limit_defaults_failed", zap.Error(err))
	}
	return cfg
}
