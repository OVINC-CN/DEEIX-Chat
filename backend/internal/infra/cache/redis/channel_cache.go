package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	goredis "github.com/go-redis/redis/v8"
)

// KEYS: [count_key, backoff_key]
// ARGV: [count_ttl_sec, base_sec, max_sec, multiplier, retry_after_sec]
var rateLimitRecordBackoffScript = goredis.NewScript(`
local count_ttl = tonumber(ARGV[1])
local base = tonumber(ARGV[2])
local max_backoff = tonumber(ARGV[3])
local multiplier = tonumber(ARGV[4])
local retry_after = tonumber(ARGV[5])

local count = redis.call('INCR', KEYS[1])
redis.call('EXPIRE', KEYS[1], count_ttl)

local backoff = base
for _ = 2, count do
	if backoff >= max_backoff then
		break
	end
	backoff = math.min(backoff * multiplier, max_backoff)
end
backoff = math.min(math.max(backoff, retry_after), max_backoff)
redis.call('SET', KEYS[2], '1', 'EX', backoff)

return backoff
`)

// channelCache 实现 repository.ChannelCacheRepository。
type channelCache struct {
	client *goredis.Client
}

// NewChannelCache 创建 ChannelCacheRepository 实现。
func NewChannelCache(client *goredis.Client) repository.ChannelCacheRepository {
	return &channelCache{client: client}
}

// ---------------------------------------------------------------------------
// 限流状态
// ---------------------------------------------------------------------------

// GetRateLimitBackoff 返回指定路由当前剩余的 rate limit 退避时长。
func (c *channelCache) GetRateLimitBackoff(ctx context.Context, upstreamID uint, routeID uint) (time.Duration, error) {
	if c.client == nil || upstreamID == 0 || routeID == 0 {
		return 0, nil
	}
	remaining, err := c.client.PTTL(ctx, rateLimitBackoffKey(upstreamID, routeID)).Result()
	if err != nil {
		return 0, err
	}
	if remaining <= 0 {
		return 0, nil
	}
	return remaining, nil
}

// RecordRateLimitBackoff 根据指数退避参数记录退避状态。
func (c *channelCache) RecordRateLimitBackoff(ctx context.Context, params repository.RateLimitBackoffParams) error {
	if c.client == nil || params.UpstreamID == 0 || params.RouteID == 0 {
		return nil
	}
	baseSec, maxSec, multiplier, retryAfterSec := normalizeRateLimitBackoffParams(params)
	return rateLimitRecordBackoffScript.Run(
		ctx,
		c.client,
		[]string{
			rateLimitBackoffCountKey(params.UpstreamID, params.RouteID),
			rateLimitBackoffKey(params.UpstreamID, params.RouteID),
		},
		int((5*time.Minute)/time.Second),
		baseSec,
		maxSec,
		multiplier,
		retryAfterSec,
	).Err()
}

// ClearRateLimitBackoff 在路由成功后清除该路由的退避状态与累计次数。
func (c *channelCache) ClearRateLimitBackoff(ctx context.Context, upstreamID uint, routeID uint) error {
	if c.client == nil || upstreamID == 0 || routeID == 0 {
		return nil
	}
	return c.client.Del(ctx, rateLimitBackoffKey(upstreamID, routeID), rateLimitBackoffCountKey(upstreamID, routeID)).Err()
}

func normalizeRateLimitBackoffParams(params repository.RateLimitBackoffParams) (int, int, int, int) {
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
	if base > maxSec {
		base = maxSec
	}
	retryAfter := params.RetryAfterSec
	if retryAfter < 0 {
		retryAfter = 0
	}
	if retryAfter > maxSec {
		retryAfter = maxSec
	}
	return base, maxSec, multiplier, retryAfter
}

// ---------------------------------------------------------------------------
// API Key 轮询计数
// ---------------------------------------------------------------------------

// IncrAPIKeyCounter 原子递增 API Key 轮询计数器。
func (c *channelCache) IncrAPIKeyCounter(ctx context.Context, upstreamID uint) (int64, bool) {
	if c.client == nil || upstreamID == 0 {
		return 0, false
	}
	next, err := c.client.Incr(ctx, apiKeyCounterKey(upstreamID)).Result()
	if err != nil || next <= 0 {
		return 0, false
	}
	return next - 1, true
}

// ---------------------------------------------------------------------------
// Redis Key 构造
// ---------------------------------------------------------------------------

func rateLimitBackoffKey(upstreamID uint, routeID uint) string {
	return fmt.Sprintf("rl:u:%d:r:%d:backoff", upstreamID, routeID)
}
func rateLimitBackoffCountKey(upstreamID uint, routeID uint) string {
	return fmt.Sprintf("rl:u:%d:r:%d:backoff_count", upstreamID, routeID)
}
func apiKeyCounterKey(id uint) string { return fmt.Sprintf("llm:u:%d:key_counter", id) }
