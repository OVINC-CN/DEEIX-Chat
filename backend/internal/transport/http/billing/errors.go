package billing

import "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/apperr"

// 由 transport 层直接判定的请求错误（路径参数、必填校验、运行时依赖缺失等）。
// 错误码与文案是前端依赖的 API 契约，改动需同步 apps/web/i18n/messages/*/errors.json。
var (
	errInvalidDailyUsageDateRange = apperr.New("billing.invalid_daily_usage_date_range", "invalid daily usage date range")
	errInvalidDailyUsageDays      = apperr.New("billing.invalid_daily_usage_days", "invalid daily usage days")
	errInvalidUserID              = apperr.New("user.invalid_id", "invalid user id")
	errPlatformModelNameRequired  = apperr.New("llm.platform_model_name_required", "platform model name is required")
	errSettingsServiceUnavailable = apperr.New("settings.service_unavailable", "settings service unavailable")
	errUpstreamServiceUnavailable = apperr.New("upstream.unavailable", "upstream service unavailable")
)

// 客户端传入的 return_url 校验失败属于请求错误（400），与公开地址未配置等服务端问题区分开。
var ()
