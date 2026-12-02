package billing

import "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/apperr"

// 用量计费哨兵随消息发送路径一起以 apperr 声明错误码与对外文案；
// 未携带对外契约的内部哨兵不得直接作为 HTTP 错误响应输出。
var (
	// ErrModelPricingRequired 付费模型缺少有效单价。
	ErrModelPricingRequired = apperr.New("billing.pricing_required", "model pricing is required")
	// ErrInvalidModelPricing 表示模型定价输入非法或目标平台模型不存在。
	ErrInvalidModelPricing = apperr.New("billing.invalid_model_pricing", "invalid model pricing")
	// ErrUsageBalanceInsufficient 按量余额不足。
	ErrUsageBalanceInsufficient = apperr.NewMasked("billing.insufficient_funds", "insufficient balance", "usage balance is insufficient")
	// ErrUsageReservationConflict 表示调用编号已被使用，不能重复消费同一预算。
	ErrUsageReservationConflict = apperr.NewMasked("billing.reservation_conflict", "usage request already exists", "usage reservation already exists")
	// ErrUsageConcurrencyLimitExceeded 表示用户同时运行的付费调用数量达到上限。
	ErrUsageConcurrencyLimitExceeded = apperr.NewMasked("billing.concurrency_limit_exceeded", "too many concurrent paid requests", "usage concurrency limit exceeded")
	// ErrInvalidBillingAccountBalance 表示管理员提交的余额无效。
	ErrInvalidBillingAccountBalance = apperr.New("billing.invalid_account_balance", "invalid billing account balance")
)
