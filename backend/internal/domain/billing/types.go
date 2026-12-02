package billing

import (
	"strings"
	"time"
)

const (
	// PricingModeToken 表示按 token 用量计费。
	PricingModeToken = "token"
	// PricingModeCall 表示按调用次数计费。
	PricingModeCall = "call"
	// PricingModeDuration 表示按生成秒数计费。
	PricingModeDuration = "duration"
	// PricingModeTiered 表示按 token 阶梯计费。
	PricingModeTiered = "tiered"

	// 空的 cache-write 计价基准保留旧版按协议区分的费率。
	CacheWritePriceBasisDirect = "direct"
	// CacheWritePriceBasisAnthropic5m 已包含 5m 溢价；原生 1h 的费用为该费率的 8/5。
	CacheWritePriceBasisAnthropic5m = "anthropic_5m"
)

// NormalizePricingMode 将计费方式规范化为领域默认值。
func NormalizePricingMode(value string) string {
	switch strings.TrimSpace(value) {
	case PricingModeCall:
		return PricingModeCall
	case PricingModeDuration:
		return PricingModeDuration
	case PricingModeTiered:
		return PricingModeTiered
	default:
		return PricingModeToken
	}
}

const (

	// BalanceTransactionTypeUsage 表示按量扣费。
	BalanceTransactionTypeUsage = "usage_debit"
	// BalanceTransactionTypeUsageReserve 表示旧版按量调用前预扣流水，仅用于识别历史记录。
	BalanceTransactionTypeUsageReserve = "usage_reserve"
	// BalanceTransactionTypeUsageRefund 表示旧版预扣退回流水，仅用于识别历史记录。
	BalanceTransactionTypeUsageRefund = "usage_refund"
	// BalanceTransactionTypeAdminSet 表示管理员设置余额。
	BalanceTransactionTypeAdminSet = "admin_set"
	// BalanceTransactionTypeRedemption 表示兑换码入账。
	BalanceTransactionTypeRedemption = "redemption"

	// UsageReservationStatusActive 表示用量预算仍被当前请求占用。
	UsageReservationStatusActive = "active"
	// UsageReservationStatusSettled 表示用量预算已经完成真实账单结算。
	UsageReservationStatusSettled = "settled"
	// UsageReservationStatusReleased 表示请求未产生账单，预算已经释放。
	UsageReservationStatusReleased = "released"
	// UsageReservationStatusReconciliation 表示上游已产生费用，但账单需要后台核对。
	UsageReservationStatusReconciliation = "reconciliation"
	// UsageReservationMaxActivePerUser 限制单个用户同时占用的付费调用预算数量。
	UsageReservationMaxActivePerUser = 5
)

// BillingAccount 表示用户按量计费账户。
type BillingAccount struct {
	ID             uint
	UserID         uint
	Currency       string
	BalanceNanousd int64
	Status         string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// BalanceTransaction 表示余额变动流水。
type BalanceTransaction struct {
	ID                  uint
	AccountID           uint
	UserID              uint
	Type                string
	AmountNanousd       int64
	BalanceAfterNanousd int64
	RefType             string
	RefID               uint
	RefNo               string
	Description         string
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

const ()

// UsageBalanceReservationRequest 描述调用前需要原子预留的风险预算。
type UsageBalanceReservationRequest struct {
	UserID           uint
	RefNo            string
	Mode             string
	RequestedNanousd int64
}

// UsageBalanceReservation 表示一次模型调用的持久化预算预留。
type UsageBalanceReservation struct {
	ID               uint
	UserID           uint
	RefNo            string
	Mode             string
	BalanceNanousd   int64
	Status           string
	UsageLedgerID    uint
	ExpiresAt        time.Time
	SettledAt        *time.Time
	ReleasedAt       *time.Time
	ReconciliationAt *time.Time
	FailureCode      string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// UsageAuthorization 表示一次上游调用在请求开始时确定的计费策略与可选预算预留。
// RefNo 是本次调用的幂等编号：有预留时与预留编号一致，无预留（self 模式、免费模型）时
// 仍作为账本的运行级幂等键，保证结算重试不会重复入账。
type UsageAuthorization struct {
	Mode        string
	RefNo       string
	Reservation *UsageBalanceReservation
}

// ModelPricing 表示平台模型名对应的统一计费单价。
type ModelPricing struct {
	ID                          uint
	PlatformModelName           string
	Currency                    string
	IsFree                      bool
	PricingMode                 string
	InputNanousdPerMTokens      int64
	CacheReadNanousdPerMTokens  int64
	CacheWriteNanousdPerMTokens int64
	CacheWritePriceBasis        string
	OutputNanousdPerMTokens     int64
	CallNanousdPerCall          int64
	DurationNanousdPerSecond    int64
	TieredPricingJSON           string
	// SchedulePricingJSON 是时段倍率配置（峰谷计费），与计费模式正交；空或 {} 表示不启用。
	SchedulePricingJSON string
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// UsageLedger 表示用量账本。
type UsageLedger struct {
	ID     uint
	UserID uint
	// RefNo 是运行级幂等键（与计费授权编号一致），同一用户下非空值唯一；为空的账本不参与幂等。
	RefNo               string
	ConversationID      uint
	ProviderProtocol    string
	UpstreamName        string
	PlatformModelName   string
	RoutedBindingCode   string
	UpstreamModelName   string
	IsFreeModel         bool
	BillingAt           time.Time
	UsageDate           time.Time
	InputTokens         int64
	CacheReadTokens     int64
	CacheWriteTokens    int64
	CacheWrite5mTokens  int64
	CacheWrite1hTokens  int64
	OutputTokens        int64
	ReasoningTokens     int64
	CallCount           int64
	DurationSeconds     int64
	LatencyMS           int64
	UsageSpeed          string
	ServiceTier         string
	BilledCurrency      string
	BilledNanousd       int64
	BalanceAfterNanousd *int64
	PricingSnapshotJSON string
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// UsageServiceItem 表示一次基础服务计费明细。
type UsageServiceItem struct {
	ServiceCode                   string
	ServiceName                   string
	PlatformModelName             string
	ProviderProtocol              string
	CacheTimeout                  string
	RequestSpeed                  string
	UsageSpeed                    string
	BillingSpeed                  string
	RequestServiceTier            string
	UsageServiceTier              string
	BillingServiceTier            string
	FastMode                      bool
	RateMultiplier                float64
	PricingMode                   string
	InputTokens                   int64
	CacheReadTokens               int64
	CacheWriteTokens              int64
	CacheWrite5mTokens            int64
	CacheWrite1hTokens            int64
	OutputTokens                  int64
	ReasoningTokens               int64
	CallCount                     int64
	DurationSeconds               int64
	InputNanousdPerMTokens        int64
	CacheReadNanousdPerMTokens    int64
	CacheWriteNanousdPerMTokens   int64
	CacheWrite5mNanousdPerMTokens int64
	CacheWrite1hNanousdPerMTokens int64
	OutputNanousdPerMTokens       int64
	CallNanousdPerCall            int64
	DurationNanousdPerSecond      int64
	InputBilledNanousd            int64
	CacheReadBilledNanousd        int64
	CacheWriteBilledNanousd       int64
	CacheWrite5mBilledNanousd     int64
	CacheWrite1hBilledNanousd     int64
	OutputBilledNanousd           int64
	CallBilledNanousd             int64
	DurationBilledNanousd         int64
	BilledNanousd                 int64
	// SchedulePeriodName / ScheduleRatePercent 记录本次命中的时段倍率；未命中为空 / 0。
	SchedulePeriodName  string
	ScheduleRatePercent int
	TieredFromTokens    int64
	TieredUpToTokens    *int64
}

// UsageMonthlySummary 表示用户月度用量聚合。
type UsageMonthlySummary struct {
	MonthStartAt     time.Time
	RecordCount      int64
	InputTokens      int64
	CacheReadTokens  int64
	CacheWriteTokens int64
	OutputTokens     int64
	ReasoningTokens  int64
	CallCount        int64
	DurationSeconds  int64
	AvgLatencyMS     int64
	BilledNanousd    int64
}

// UsageDailySummary 表示用户每日用量聚合。
type UsageDailySummary struct {
	UsageDate        time.Time
	RecordCount      int64
	InputTokens      int64
	CacheReadTokens  int64
	CacheWriteTokens int64
	OutputTokens     int64
	ReasoningTokens  int64
	CallCount        int64
	DurationSeconds  int64
	AvgLatencyMS     int64
	BilledNanousd    int64
	Models           []UsageDailyModelSummary
}

// UsageDailyModelSummary 表示用户每日模型维度用量聚合。
type UsageDailyModelSummary struct {
	PlatformModelName string
	RecordCount       int64
	InputTokens       int64
	CacheReadTokens   int64
	CacheWriteTokens  int64
	OutputTokens      int64
	ReasoningTokens   int64
	CallCount         int64
	DurationSeconds   int64
	AvgLatencyMS      int64
	BilledNanousd     int64
}

// UsageStatisticsMetrics 表示一组聚合后的用量指标。
type UsageStatisticsMetrics struct {
	RecordCount      int64
	InputTokens      int64
	CacheReadTokens  int64
	CacheWriteTokens int64
	OutputTokens     int64
	ReasoningTokens  int64
	CallCount        int64
	AvgLatencyMS     int64
	BilledNanousd    int64
}

// UsageStatisticsTrendPoint 表示一个按日或按月聚合的趋势点。
type UsageStatisticsTrendPoint struct {
	PeriodStart time.Time
	Metrics     UsageStatisticsMetrics
}

// UsageStatisticsModelRank 表示平台模型的用量排名项。
type UsageStatisticsModelRank struct {
	PlatformModelName string
	Metrics           UsageStatisticsMetrics
	Trend             []UsageStatisticsTrendPoint
}

// UsageStatisticsUserRank 表示用户的用量排名项。
type UsageStatisticsUserRank struct {
	UserID  uint
	Metrics UsageStatisticsMetrics
	Trend   []UsageStatisticsTrendPoint
}

// UsageStatistics 表示管理员仪表盘使用的全局用量聚合。
type UsageStatistics struct {
	Granularity string
	Totals      UsageStatisticsMetrics
	Trend       []UsageStatisticsTrendPoint
	TopModels   []UsageStatisticsModelRank
	TopUsers    []UsageStatisticsUserRank
}
