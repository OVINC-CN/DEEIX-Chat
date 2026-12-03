package channel

import (
	"context"
	"encoding/json"
	"strings"

	domainchannel "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/channel"
)

// ---------------------------------------------------------------------------
// 私有 JSON 解析类型（仅限 infra 层使用，不对外暴露）
// ---------------------------------------------------------------------------

type jsonRateLimitDefaults struct {
	BackoffBaseSec    int `json:"backoff_base_sec"`
	BackoffMaxSec     int `json:"backoff_max_sec"`
	BackoffMultiplier int `json:"backoff_multiplier"`
}

// ---------------------------------------------------------------------------
// 全局配置解析方法（实现 ChannelRepository 接口新增方法）
// ---------------------------------------------------------------------------

// GetRateLimitDefaults 从全局配置读取限流退避默认参数，返回含默认值的 domain 类型。
func (r *Repo) GetRateLimitDefaults(ctx context.Context) (domainchannel.RateLimitDefaults, error) {
	defaults := domainchannel.RateLimitDefaults{
		BackoffBaseSec:    5,
		BackoffMaxSec:     60,
		BackoffMultiplier: 2,
	}
	item, err := r.GetLLMSetting(ctx, "rate_limit.defaults")
	if err != nil || strings.TrimSpace(item.Value) == "" {
		return defaults, nil
	}
	var raw jsonRateLimitDefaults
	if err = json.Unmarshal([]byte(item.Value), &raw); err != nil {
		return defaults, nil
	}
	if raw.BackoffBaseSec > 0 {
		defaults.BackoffBaseSec = raw.BackoffBaseSec
	}
	if raw.BackoffMaxSec > 0 {
		defaults.BackoffMaxSec = raw.BackoffMaxSec
	}
	if raw.BackoffMultiplier > 0 {
		defaults.BackoffMultiplier = raw.BackoffMultiplier
	}
	return defaults, nil
}
