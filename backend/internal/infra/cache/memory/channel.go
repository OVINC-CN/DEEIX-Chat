package memory

import (
	"context"
	"time"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
)

type rateLimitState struct {
	backoffUntil time.Time
	backoffCount int64
	countExpires time.Time
}

// apiKeyCounter 记录 API Key 轮询计数与最近使用时间，供周期清扫回收闲置条目。
type apiKeyCounter struct {
	next     int64
	lastUsed time.Time
}

type routeRateLimitKey struct {
	upstreamID uint
	routeID    uint
}

// GetRateLimitBackoff 返回路由维度限流退避的剩余时间。
func (c *Cache) GetRateLimitBackoff(ctx context.Context, upstreamID uint, routeID uint) (time.Duration, error) {
	if upstreamID == 0 || routeID == 0 {
		return 0, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	remaining := time.Until(c.rateLimits[routeRateLimitKey{upstreamID: upstreamID, routeID: routeID}].backoffUntil)
	if remaining <= 0 {
		return 0, nil
	}
	return remaining, nil
}

// RecordRateLimitBackoff 记录一次限流事件并计算下次重试时间。
func (c *Cache) RecordRateLimitBackoff(ctx context.Context, params repository.RateLimitBackoffParams) error {
	if params.UpstreamID == 0 || params.RouteID == 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	key := routeRateLimitKey{upstreamID: params.UpstreamID, routeID: params.RouteID}
	state := c.rateLimits[key]
	now := time.Now()
	if now.After(state.countExpires) {
		state.backoffCount = 0
	}
	state.backoffCount++
	state.countExpires = now.Add(5 * time.Minute)
	state.backoffUntil = now.Add(time.Duration(calculateBackoffSeconds(state.backoffCount, params)) * time.Second)
	c.rateLimits[key] = state
	c.maybeSweepLocked(now)
	return nil
}

// ClearRateLimitBackoff 移除路由维度的限流退避。
func (c *Cache) ClearRateLimitBackoff(ctx context.Context, upstreamID uint, routeID uint) error {
	if upstreamID == 0 || routeID == 0 {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.rateLimits, routeRateLimitKey{upstreamID: upstreamID, routeID: routeID})
	return nil
}

// IncrAPIKeyCounter 返回并推进上游的下一个 API key 计数器。
func (c *Cache) IncrAPIKeyCounter(ctx context.Context, upstreamID uint) (int64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	counter := c.keyCounters[upstreamID]
	next := counter.next
	c.keyCounters[upstreamID] = apiKeyCounter{next: next + 1, lastUsed: now}
	c.maybeSweepLocked(now)
	return next, true
}

func calculateBackoffSeconds(attempt int64, params repository.RateLimitBackoffParams) int {
	base := params.BackoffBaseSec
	if base <= 0 {
		base = 5
	}
	maxSec := params.BackoffMaxSec
	if maxSec <= 0 {
		maxSec = 60
	}
	multiplier := params.BackoffMultiplier
	if multiplier <= 1 {
		multiplier = 2
	}
	backoff := base
	for i := int64(1); i < attempt; i++ {
		if backoff >= maxSec {
			backoff = maxSec
			break
		}
		backoff *= multiplier
		if backoff >= maxSec {
			backoff = maxSec
			break
		}
	}
	if params.RetryAfterSec > backoff {
		backoff = params.RetryAfterSec
	}
	if backoff > maxSec {
		return maxSec
	}
	return backoff
}
