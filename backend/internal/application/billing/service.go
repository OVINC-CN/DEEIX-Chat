package billing

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/pkg/textutil"

	domainbilling "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/billing"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/pagination"
)

const (
	defaultMonthlyUsageMonths  = 12
	maxMonthlyUsageMonths      = 24
	defaultDailyUsageDays      = 30
	maxDailyUsageDays          = 90
	publicModelPricingCacheTTL = 30 * time.Second
	nativeToolPricingSource    = "provider_official_defaults"
)

// UserBillingAccountSnapshot 描述用户按量余额的派生结果。
type UserBillingAccountSnapshot struct {
	UserID         uint
	Currency       string
	BalanceNanousd int64
	Status         string
}

// Service 封装计费业务能力。
type Service struct {
	repo repository.BillingRepository

	publicPricingMu               sync.RWMutex
	publicPricingByModel          map[string]PublicModelPricing
	publicPricingValidUntil       time.Time
	modelPricingInvalidator       func()
	platformModelIdentityResolver platformModelIdentityResolver
	modelPricingCatalog           modelPricingCatalogProvider
	auditWriter                   auditWriter
}

// composeRatePercent 按百分比叠加倍率（100 = 1.0x）。
func composeRatePercent(base billingRateMultiplier, percent int) billingRateMultiplier {
	if percent <= 0 || percent == 100 {
		return base
	}
	base = normalizeBillingRateMultiplier(base)
	return billingRateMultiplier{
		Numerator:   base.Numerator * int64(percent),
		Denominator: base.Denominator * 100,
	}
}

type platformModelIdentityResolver interface {
	ResolvePlatformModelIdentity(ctx context.Context, platformModelName string) (PlatformModelIdentity, error)
}

type modelPricingCatalogProvider interface {
	ListActivePlatformModelNames(ctx context.Context) (map[string]struct{}, error)
	SupportsVideoGeneration(ctx context.Context, platformModelName string) (bool, error)
}

// UsagePricingInput 定义账单计算入参。
type UsagePricingInput struct {
	Authorization       *domainbilling.UsageAuthorization
	UserID              uint
	ConversationID      uint
	PlatformModelName   string
	RoutedBindingCode   string
	ProviderProtocol    string
	UpstreamName        string
	UpstreamModelName   string
	CacheTimeout        string
	RequestSpeed        string
	UsageSpeed          string
	RequestServiceTier  string
	UsageServiceTier    string
	UsageSource         string
	ServiceOnly         bool
	InputTokens         int64
	CacheReadTokens     int64
	CacheWriteTokens    int64
	CacheWrite5mTokens  int64
	CacheWrite1hTokens  int64
	OutputTokens        int64
	ReasoningTokens     int64
	CallCount           int64
	DurationBillable    bool
	DurationSeconds     int64
	MediaType           string
	InputImageCount     int64
	LatencyMS           int64
	ServerSideToolUsage map[string]int64
	ServiceItems        []ServiceUsageInput
	RawUsageJSON        string
	BillingAt           time.Time
}

func upstreamUsageSnapshot(input UsagePricingInput) any {
	raw := strings.TrimSpace(input.RawUsageJSON)
	if raw == "" {
		return map[string]any{}
	}
	var decoded any
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return map[string]any{}
	}
	switch value := decoded.(type) {
	case map[string]any:
		return value
	case []any:
		return value
	default:
		return map[string]any{}
	}
}

// PlatformModelIdentity 描述一次计费需要用到的平台模型身份。
type PlatformModelIdentity struct {
	PlatformModelID   uint
	PlatformModelName string
	ModelVendor       string
	ModelIcon         string
}

// ServiceUsageInput 定义基础服务计费入参。
type ServiceUsageInput struct {
	ServiceCode        string
	ServiceName        string
	PlatformModelName  string
	UpstreamModelName  string
	ProviderProtocol   string
	CacheTimeout       string
	RequestSpeed       string
	UsageSpeed         string
	RequestServiceTier string
	UsageServiceTier   string
	InputTokens        int64
	CacheReadTokens    int64
	CacheWriteTokens   int64
	CacheWrite5mTokens int64
	CacheWrite1hTokens int64
	OutputTokens       int64
	ReasoningTokens    int64
	CallCount          int64
}

// ModelPricingInput 定义模型单价保存入参。金额字段均为 nano USD。
type ModelPricingInput struct {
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
	SchedulePricingJSON         string
}

// UsageListFilter 描述用户用量账本的筛选和排序条件。
type UsageListFilter struct {
	Query  string
	Status string
	Sort   string
}

// UsageLogListFilter 描述管理员调用日志筛选和排序条件。
type UsageLogListFilter struct {
	Query             string
	PlatformModelName string
	BillingMode       string
	UserID            uint
	CreatedFrom       *time.Time
	CreatedTo         *time.Time
	Sort              string
}

type tieredPricingConfig struct {
	Tiers []tieredPricingTier `json:"tiers"`
}

type tieredPricingTier struct {
	UpToTokens                  int64   `json:"upToTokens"`
	InputUSDPerMTokens          float64 `json:"inputUSDPerMTokens"`
	CacheReadUSDPerMTokens      float64 `json:"cacheReadUSDPerMTokens"`
	CacheWriteUSDPerMTokens     float64 `json:"cacheWriteUSDPerMTokens"`
	OutputUSDPerMTokens         float64 `json:"outputUSDPerMTokens"`
	inputNanousdPerMTokens      int64
	cacheReadNanousdPerMTokens  int64
	cacheWriteNanousdPerMTokens int64
	outputNanousdPerMTokens     int64
}

type billingRateMultiplier struct {
	Numerator   int64
	Denominator int64
}

type resolvedTieredPricingTier struct {
	tier       tieredPricingTier
	fromTokens int64
	upToTokens *int64
}

// BillingAccountBalanceInput 定义管理员设置余额入参。
type BillingAccountBalanceInput struct {
	UserID      uint
	BalanceUSD  float64
	RefNo       string
	Description string
}

// NewService 创建服务。
func NewService(repo repository.BillingRepository) *Service {
	return &Service{repo: repo}
}

// SetModelPricingInvalidator 注入模型定价变更后的外部缓存失效回调。
func (s *Service) SetModelPricingInvalidator(invalidator func()) {
	if s == nil {
		return
	}
	s.modelPricingInvalidator = invalidator
}

// SetPlatformModelIdentityResolver 注入平台模型身份解析器。
func (s *Service) SetPlatformModelIdentityResolver(resolver platformModelIdentityResolver) {
	if s == nil {
		return
	}
	s.platformModelIdentityResolver = resolver
}

// SetModelPricingCatalogProvider 注入可定价模型目录，用于隐藏和拒绝孤立定价。
func (s *Service) SetModelPricingCatalogProvider(provider modelPricingCatalogProvider) {
	if s == nil {
		return
	}
	s.modelPricingCatalog = provider
}

func (s *Service) invalidatePublicModelPricingCache() {
	if s == nil {
		return
	}
	s.publicPricingMu.Lock()
	s.publicPricingByModel = nil
	s.publicPricingValidUntil = time.Time{}
	s.publicPricingMu.Unlock()
	if s.modelPricingInvalidator != nil {
		s.modelPricingInvalidator()
	}
}

// ListBillingAccountSnapshots 批量查询用户按量余额。
func (s *Service) ListBillingAccountSnapshots(ctx context.Context, userIDs []uint) (map[uint]UserBillingAccountSnapshot, error) {
	results := make(map[uint]UserBillingAccountSnapshot, len(userIDs))
	for _, userID := range userIDs {
		if userID == 0 {
			continue
		}
		results[userID] = UserBillingAccountSnapshot{
			UserID:         userID,
			Currency:       "USD",
			BalanceNanousd: 0,
			Status:         "active",
		}
	}
	if len(results) == 0 {
		return results, nil
	}
	accounts, err := s.repo.ListBillingAccountsByUserIDs(ctx, userIDs)
	if err != nil {
		return nil, err
	}
	for _, account := range accounts {
		results[account.UserID] = UserBillingAccountSnapshot{
			UserID:         account.UserID,
			Currency:       textutil.FirstNonEmpty(account.Currency, "USD"),
			BalanceNanousd: account.BalanceNanousd,
			Status:         textutil.FirstNonEmpty(account.Status, "active"),
		}
	}
	return results, nil
}

// RecordUsageWithAuthorization 按请求开始时的计费授权记录用量并结算预算。
func (s *Service) RecordUsageWithAuthorization(ctx context.Context, usage *domainbilling.UsageLedger, authorization *domainbilling.UsageAuthorization) error {
	if usage == nil {
		return nil
	}
	var reservation *domainbilling.UsageBalanceReservation
	if authorization != nil {
		reservation = authorization.Reservation
	}
	if err := s.repo.AddUsageAndSettleBalance(ctx, usage, reservation); err != nil {
		if errors.Is(err, repository.ErrInsufficientBalance) {
			return ErrUsageBalanceInsufficient
		}
		if errors.Is(err, repository.ErrConflict) {
			return ErrUsageReservationConflict
		}
		return err
	}
	return nil
}

// AuthorizeUsage 为按量付费调用原子预留预算。
func (s *Service) AuthorizeUsage(ctx context.Context, userID uint, platformModelName string, refNo string) (*domainbilling.UsageAuthorization, error) {
	authorization := &domainbilling.UsageAuthorization{Mode: "usage", RefNo: strings.TrimSpace(refNo)}
	if err := s.ensureModelPricingAuthorizable(ctx, platformModelName); err != nil {
		if errors.Is(err, errModelPricingFree) {
			return authorization, nil
		}
		return nil, err
	}
	reservationNanousd, err := s.repo.GetBillingPrepaidAmountNanousd(ctx)
	if err != nil {
		return nil, err
	}
	request := domainbilling.UsageBalanceReservationRequest{
		UserID:           userID,
		RefNo:            authorization.RefNo,
		Mode:             "usage",
		RequestedNanousd: reservationNanousd,
	}
	reservation, err := s.repo.ReserveUsageBalance(ctx, request)
	if err != nil {
		if errors.Is(err, repository.ErrUsageReservationLimitExceeded) {
			return nil, ErrUsageConcurrencyLimitExceeded
		}
		if errors.Is(err, repository.ErrInsufficientBalance) {
			return nil, ErrUsageBalanceInsufficient
		}
		if errors.Is(err, repository.ErrConflict) {
			return nil, ErrUsageReservationConflict
		}
		return nil, err
	}
	authorization.Reservation = reservation
	return authorization, nil
}

// errModelPricingFree 是 ensureModelPricingAuthorizable 的内部信号：模型免费，无需预留预算。
var errModelPricingFree = errors.New("model pricing is free")

// ensureModelPricingAuthorizable 校验平台模型具备可执行的价格配置。
func (s *Service) ensureModelPricingAuthorizable(ctx context.Context, platformModelName string) error {
	pricing, err := s.getResolvedModelPricing(ctx, platformModelName)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	if pricing == nil {
		return ErrModelPricingRequired
	}
	if pricing.IsFree {
		return errModelPricingFree
	}
	if domainbilling.NormalizePricingMode(pricing.PricingMode) == domainbilling.PricingModeDuration {
		if s.modelPricingCatalog == nil {
			return ErrModelPricingRequired
		}
		supported, supportErr := s.modelPricingCatalog.SupportsVideoGeneration(ctx, platformModelName)
		if supportErr != nil {
			return supportErr
		}
		if !supported {
			return ErrModelPricingRequired
		}
	}
	return nil
}

// UsageEstimateInput 描述请求形状确定后可预估的成本要素。尚未发生的输入按非缓存单价估算
// （缓存命中只会更便宜），已观测的缓存读写按各自单价计入；OutputTokens 是计费输出总量
// （可见输出 + 思考），尚未发生的部分只计入请求明确限定的最大输出，未限定时为 0。
type UsageEstimateInput struct {
	PlatformModelName  string
	ProviderProtocol   string
	UpstreamModelName  string
	CacheTimeout       string
	RequestSpeed       string
	RequestServiceTier string
	InputTokens        int64
	CacheReadTokens    int64
	CacheWriteTokens   int64
	OutputTokens       int64
	CallCount          int64
	DurationSeconds    int64
}

// usageEstimateTokenRates 是一次估算使用的基础单价（纳美元/百万 token），倍率在计算时统一套用。
type usageEstimateTokenRates struct {
	input      int64
	cacheRead  int64
	cacheWrite int64
	output     int64
}

func calcEstimatedTokenNanousd(input UsageEstimateInput, rates usageEstimateTokenRates, multiplier billingRateMultiplier) int64 {
	return calcNanousdByToken(clampNonNegative(input.InputTokens), applyRateMultiplier(rates.input, multiplier)) +
		calcNanousdByToken(clampNonNegative(input.CacheReadTokens), applyRateMultiplier(rates.cacheRead, multiplier)) +
		calcNanousdByToken(clampNonNegative(input.CacheWriteTokens), applyRateMultiplier(rates.cacheWrite, multiplier)) +
		calcNanousdByToken(clampNonNegative(input.OutputTokens), applyRateMultiplier(rates.output, multiplier))
}

// EstimateUsageNanousd 按模型定价与适用倍率估算一次调用的成本，用于在上游调用前校验预算。
// 与账本使用同一套单价、阶梯、速度档位与时段倍率；免费模型或未配置价格返回 0。
func (s *Service) EstimateUsageNanousd(ctx context.Context, input UsageEstimateInput) (int64, error) {
	platformModelName := strings.TrimSpace(input.PlatformModelName)
	pricing, err := s.getResolvedModelPricing(ctx, platformModelName)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return 0, err
	}
	if pricing == nil || pricing.IsFree {
		return 0, nil
	}
	providerProtocol := strings.TrimSpace(input.ProviderProtocol)
	requestSpeed := normalizeUsageSpeed(input.RequestSpeed)
	requestServiceTier := normalizeOpenAIServiceTier(input.RequestServiceTier)
	rateMultiplier := resolveUsageRateMultiplier(
		providerProtocol,
		platformModelName,
		input.UpstreamModelName,
		isAnthropicFastMode(providerProtocol, "", requestSpeed),
		resolveBillingServiceTier(providerProtocol, requestServiceTier),
	)
	if schedule := resolveSchedulePeriodJSON(pricing.SchedulePricingJSON, time.Now()); schedule != nil {
		rateMultiplier = composeRatePercent(rateMultiplier, schedule.RatePercent)
	}

	switch domainbilling.NormalizePricingMode(pricing.PricingMode) {
	case domainbilling.PricingModeCall:
		callCount := input.CallCount
		if callCount <= 0 {
			callCount = 1
		}
		return callCount * applyRateMultiplier(pricing.CallNanousdPerCall, rateMultiplier), nil
	case domainbilling.PricingModeDuration:
		return clampNonNegative(input.DurationSeconds) * applyRateMultiplier(pricing.DurationNanousdPerSecond, rateMultiplier), nil
	case domainbilling.PricingModeTiered:
		tiers, err := parseTieredPricingTiers(pricing.TieredPricingJSON)
		if err != nil {
			return 0, err
		}
		// 阶梯与账本一致：按输入侧总量（非缓存 + 缓存读 + 缓存写）选档。
		tier := resolveTieredPricingTier(tieredPricingInputTokens(input.InputTokens, input.CacheReadTokens, input.CacheWriteTokens), tiers).tier
		return calcEstimatedTokenNanousd(input, usageEstimateTokenRates{
			input:      tier.inputNanousdPerMTokens,
			cacheRead:  tierCacheReadRate(tier),
			cacheWrite: resolveCacheWriteNanousdPerMTokens(tierCacheWriteRate(tier), pricing.CacheWritePriceBasis, providerProtocol, input.CacheTimeout),
			output:     tier.outputNanousdPerMTokens,
		}, rateMultiplier), nil
	default:
		return calcEstimatedTokenNanousd(input, usageEstimateTokenRates{
			input:      pricing.InputNanousdPerMTokens,
			cacheRead:  pricing.CacheReadNanousdPerMTokens,
			cacheWrite: resolveCacheWriteNanousdPerMTokens(pricing.CacheWriteNanousdPerMTokens, pricing.CacheWritePriceBasis, providerProtocol, input.CacheTimeout),
			output:     pricing.OutputNanousdPerMTokens,
		}, rateMultiplier), nil
	}
}

// EnsureUsageAuthorizationBudget 在请求形状确定后把预算预留抬高到不低于 requiredNanousd。
// 授权时的预留只是管理端配置的风险预算，这里用真实请求形状的预估成本补足，让余额不足的请求
// 在产生任何上游费用之前被拒绝。免费模型没有预留或预留已足够时无操作。
// 结算按数据库中的预留行进行，授权快照只用于定位预留，因此这里不回写内存中的金额。
func (s *Service) EnsureUsageAuthorizationBudget(ctx context.Context, authorization *domainbilling.UsageAuthorization, requiredNanousd int64) error {
	if authorization == nil || authorization.Reservation == nil || requiredNanousd <= 0 {
		return nil
	}
	reservation := authorization.Reservation
	if requiredNanousd <= reservation.BalanceNanousd {
		return nil
	}
	err := s.repo.RaiseUsageBalanceReservation(ctx, reservation.UserID, reservation.RefNo, requiredNanousd)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, repository.ErrInsufficientBalance):
		return ErrUsageBalanceInsufficient
	case errors.Is(err, repository.ErrConflict):
		return ErrUsageReservationConflict
	default:
		return err
	}
}

// ReleaseUsageAuthorization 在调用未产生可计费用量时释放预算。
func (s *Service) ReleaseUsageAuthorization(ctx context.Context, authorization *domainbilling.UsageAuthorization) error {
	if authorization == nil || authorization.Reservation == nil {
		return nil
	}
	reservation := authorization.Reservation
	return s.repo.ReleaseUsageBalanceReservation(ctx, reservation.UserID, reservation.RefNo)
}

// RenewUsageAuthorization 延长仍在运行的付费调用预算租约。
func (s *Service) RenewUsageAuthorization(ctx context.Context, authorization *domainbilling.UsageAuthorization) error {
	if authorization == nil || authorization.Reservation == nil {
		return nil
	}
	reservation := authorization.Reservation
	return s.repo.RenewUsageBalanceReservation(ctx, reservation.UserID, reservation.RefNo)
}

// MarkUsageAuthorizationForReconciliation 保留已产生上游费用但尚未完成账单的预算。
func (s *Service) MarkUsageAuthorizationForReconciliation(ctx context.Context, authorization *domainbilling.UsageAuthorization, failureCode string) error {
	if authorization == nil || authorization.Reservation == nil {
		return nil
	}
	reservation := authorization.Reservation
	return s.repo.MarkUsageReservationReconciliationRequired(ctx, reservation.UserID, reservation.RefNo, failureCode)
}

// BuildUsageLedger 根据模型单价与用量构建账本记录。
func (s *Service) BuildUsageLedger(ctx context.Context, input UsagePricingInput) (*domainbilling.UsageLedger, error) {
	platformModelName := strings.TrimSpace(input.PlatformModelName)

	providerProtocol := strings.TrimSpace(input.ProviderProtocol)
	usageSpeed := normalizeUsageSpeed(input.UsageSpeed)
	requestSpeed := normalizeUsageSpeed(input.RequestSpeed)
	billingSpeed := resolveBillingSpeed(providerProtocol, usageSpeed, requestSpeed)
	requestServiceTier := normalizeOpenAIServiceTier(input.RequestServiceTier)
	usageServiceTier := normalizeOpenAIServiceTier(input.UsageServiceTier)
	billingServiceTier := resolveBillingServiceTier(providerProtocol, usageServiceTier)
	fastMode := isAnthropicFastMode(providerProtocol, usageSpeed, requestSpeed)
	rateMultiplier := resolveUsageRateMultiplier(providerProtocol, platformModelName, input.UpstreamModelName, fastMode, billingServiceTier)
	identity, err := s.resolvePlatformModelIdentity(ctx, platformModelName)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}
	cacheWriteTokens, cacheWrite5mTokens, cacheWrite1hTokens := normalizeCacheWriteTokenBreakdown(
		input.CacheWriteTokens,
		input.CacheWrite5mTokens,
		input.CacheWrite1hTokens,
		providerProtocol,
		input.CacheTimeout,
	)
	refNo := ""
	if input.Authorization != nil {
		refNo = strings.TrimSpace(input.Authorization.RefNo)
	}
	pricing, err := s.repo.GetModelPricing(ctx, platformModelName)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}
	// 时段按账本时间命中，预留与结算在同一时刻语义下保持一致。
	ledgerAt := input.BillingAt
	if ledgerAt.IsZero() {
		ledgerAt = time.Now()
	}
	var schedulePeriod *ResolvedSchedulePeriod
	if pricing != nil && !pricing.IsFree {
		schedulePeriod = resolveSchedulePeriodJSON(pricing.SchedulePricingJSON, ledgerAt)
		if schedulePeriod != nil {
			rateMultiplier = composeRatePercent(rateMultiplier, schedulePeriod.RatePercent)
		}
	}
	if !input.ServiceOnly && pricing == nil {
		// 授权后价格被删除时必须进入待核对流程，不能把已发生的上游用量静默记为 0。
		return nil, ErrModelPricingRequired
	}
	if !input.ServiceOnly && pricing != nil && !pricing.IsFree && domainbilling.NormalizePricingMode(pricing.PricingMode) == domainbilling.PricingModeDuration {
		if !input.DurationBillable || input.DurationSeconds <= 0 {
			// 请求开始后的模型能力或结果状态发生变化时，宁可进入待核对流程，也不能静默记成零费用。
			return nil, ErrModelPricingRequired
		}
	}

	currency := "USD"
	var inputNanousdPerMTokens int64
	var cacheReadNanousdPerMTokens int64
	var cacheWriteNanousdPerMTokens int64
	var outputNanousdPerMTokens int64
	var callNanousdPerCall int64
	var durationNanousdPerSecond int64
	var baseInputNanousdPerMTokens int64
	var baseCacheReadNanousdPerMTokens int64
	var baseCacheWriteNanousdPerMTokens int64
	var baseCacheWrite5mNanousdPerMTokens int64
	var baseCacheWrite1hNanousdPerMTokens int64
	var baseOutputNanousdPerMTokens int64
	var baseCallNanousdPerCall int64
	var baseDurationNanousdPerSecond int64
	var cacheWrite5mNanousdPerMTokens int64
	var cacheWrite1hNanousdPerMTokens int64
	var tieredPricingJSON string
	var schedulePricingJSON string
	var cacheWritePriceBasis string
	var tieredTiers []tieredPricingTier
	pricingMode := domainbilling.PricingModeToken
	isFreeModel := pricing != nil && pricing.IsFree
	if pricing != nil {
		currency = pricing.Currency
		cacheWritePriceBasis = pricing.CacheWritePriceBasis
		pricingMode = domainbilling.NormalizePricingMode(pricing.PricingMode)
		tieredPricingJSON = strings.TrimSpace(pricing.TieredPricingJSON)
		schedulePricingJSON = strings.TrimSpace(pricing.SchedulePricingJSON)
	}
	schedulePeriodName := ""
	scheduleRatePercent := 0
	if schedulePeriod != nil {
		schedulePeriodName = schedulePeriod.Name
		scheduleRatePercent = schedulePeriod.RatePercent
	}
	if !input.ServiceOnly && pricing != nil && !pricing.IsFree {
		switch pricingMode {
		case domainbilling.PricingModeCall:
			baseCallNanousdPerCall = pricing.CallNanousdPerCall
			callNanousdPerCall = applyRateMultiplier(baseCallNanousdPerCall, rateMultiplier)
		case domainbilling.PricingModeDuration:
			baseDurationNanousdPerSecond = pricing.DurationNanousdPerSecond
			durationNanousdPerSecond = applyRateMultiplier(baseDurationNanousdPerSecond, rateMultiplier)
		case domainbilling.PricingModeTiered:
			tieredTiers, err = parseTieredPricingTiers(tieredPricingJSON)
			if err != nil {
				return nil, err
			}
		case domainbilling.PricingModeToken:
			baseInputNanousdPerMTokens = pricing.InputNanousdPerMTokens
			baseCacheReadNanousdPerMTokens = pricing.CacheReadNanousdPerMTokens
			baseCacheWriteNanousdPerMTokens = resolveCacheWriteNanousdPerMTokens(
				pricing.CacheWriteNanousdPerMTokens,
				pricing.CacheWritePriceBasis,
				providerProtocol,
				input.CacheTimeout,
			)
			baseCacheWrite5mNanousdPerMTokens = resolveCacheWriteNanousdPerMTokens(
				pricing.CacheWriteNanousdPerMTokens,
				pricing.CacheWritePriceBasis,
				providerProtocol,
				"5m",
			)
			baseCacheWrite1hNanousdPerMTokens = resolveCacheWriteNanousdPerMTokens(
				pricing.CacheWriteNanousdPerMTokens,
				pricing.CacheWritePriceBasis,
				providerProtocol,
				"1h",
			)
			baseOutputNanousdPerMTokens = pricing.OutputNanousdPerMTokens
			inputNanousdPerMTokens = applyRateMultiplier(baseInputNanousdPerMTokens, rateMultiplier)
			cacheReadNanousdPerMTokens = applyRateMultiplier(baseCacheReadNanousdPerMTokens, rateMultiplier)
			cacheWriteNanousdPerMTokens = applyRateMultiplier(baseCacheWriteNanousdPerMTokens, rateMultiplier)
			cacheWrite5mNanousdPerMTokens = applyRateMultiplier(baseCacheWrite5mNanousdPerMTokens, rateMultiplier)
			cacheWrite1hNanousdPerMTokens = applyRateMultiplier(baseCacheWrite1hNanousdPerMTokens, rateMultiplier)
			outputNanousdPerMTokens = applyRateMultiplier(baseOutputNanousdPerMTokens, rateMultiplier)
		}
	}

	callCount := input.CallCount
	if callCount <= 0 {
		callCount = 1
	}
	durationSeconds := int64(0)
	if input.DurationBillable {
		durationSeconds = input.DurationSeconds
		if durationSeconds < 0 {
			durationSeconds = 0
		}
	}
	var inputBilledNanousd int64
	var cacheReadBilledNanousd int64
	var cacheWriteBilledNanousd int64
	var outputBilledNanousd int64
	var callBilledNanousd int64
	var durationBilledNanousd int64
	var tieredFromTokens int64
	var tieredUpToTokens *int64
	switch pricingMode {
	case domainbilling.PricingModeCall:
		if !input.ServiceOnly {
			callBilledNanousd = callCount * callNanousdPerCall
		}
	case domainbilling.PricingModeDuration:
		if !input.ServiceOnly {
			durationBilledNanousd = durationSeconds * durationNanousdPerSecond
		}
	case domainbilling.PricingModeTiered:
		if !input.ServiceOnly {
			tieredInputTokens := tieredPricingInputTokens(input.InputTokens, input.CacheReadTokens, cacheWriteTokens)
			resolvedTier := resolveTieredPricingTier(tieredInputTokens, tieredTiers)
			tier := resolvedTier.tier
			tieredFromTokens = resolvedTier.fromTokens
			tieredUpToTokens = resolvedTier.upToTokens
			baseInputNanousdPerMTokens = tier.inputNanousdPerMTokens
			baseCacheReadNanousdPerMTokens = tierCacheReadRate(tier)
			baseCacheWriteNanousdPerMTokens = resolveCacheWriteNanousdPerMTokens(
				tierCacheWriteRate(tier),
				pricing.CacheWritePriceBasis,
				providerProtocol,
				input.CacheTimeout,
			)
			baseCacheWrite5mNanousdPerMTokens = resolveCacheWriteNanousdPerMTokens(
				tierCacheWriteRate(tier),
				pricing.CacheWritePriceBasis,
				providerProtocol,
				"5m",
			)
			baseCacheWrite1hNanousdPerMTokens = resolveCacheWriteNanousdPerMTokens(
				tierCacheWriteRate(tier),
				pricing.CacheWritePriceBasis,
				providerProtocol,
				"1h",
			)
			baseOutputNanousdPerMTokens = tier.outputNanousdPerMTokens
			inputNanousdPerMTokens = applyRateMultiplier(baseInputNanousdPerMTokens, rateMultiplier)
			cacheReadNanousdPerMTokens = applyRateMultiplier(baseCacheReadNanousdPerMTokens, rateMultiplier)
			cacheWriteNanousdPerMTokens = applyRateMultiplier(baseCacheWriteNanousdPerMTokens, rateMultiplier)
			cacheWrite5mNanousdPerMTokens = applyRateMultiplier(baseCacheWrite5mNanousdPerMTokens, rateMultiplier)
			cacheWrite1hNanousdPerMTokens = applyRateMultiplier(baseCacheWrite1hNanousdPerMTokens, rateMultiplier)
			outputNanousdPerMTokens = applyRateMultiplier(baseOutputNanousdPerMTokens, rateMultiplier)
			inputBilledNanousd = calcNanousdByToken(input.InputTokens, inputNanousdPerMTokens)
			cacheReadBilledNanousd = calcNanousdByToken(input.CacheReadTokens, cacheReadNanousdPerMTokens)
			cacheWriteBilledNanousd = calcCacheWriteBilledNanousd(cacheWriteTokens, cacheWrite5mTokens, cacheWrite1hTokens, cacheWriteNanousdPerMTokens, cacheWrite5mNanousdPerMTokens, cacheWrite1hNanousdPerMTokens)
			outputBilledNanousd = calcNanousdByToken(input.OutputTokens+input.ReasoningTokens, outputNanousdPerMTokens)
		}
	default:
		if !input.ServiceOnly {
			inputBilledNanousd = calcNanousdByToken(input.InputTokens, inputNanousdPerMTokens)
			cacheReadBilledNanousd = calcNanousdByToken(input.CacheReadTokens, cacheReadNanousdPerMTokens)
			cacheWriteBilledNanousd = calcCacheWriteBilledNanousd(cacheWriteTokens, cacheWrite5mTokens, cacheWrite1hTokens, cacheWriteNanousdPerMTokens, cacheWrite5mNanousdPerMTokens, cacheWrite1hNanousdPerMTokens)
			outputBilledNanousd = calcNanousdByToken(input.OutputTokens+input.ReasoningTokens, outputNanousdPerMTokens)
		}
	}
	serviceItems, serviceBilledNanousd, err := s.buildUsageServiceItems(ctx, input.ServiceItems)
	if err != nil {
		return nil, err
	}
	billedNanousd := inputBilledNanousd + cacheReadBilledNanousd + cacheWriteBilledNanousd + outputBilledNanousd + callBilledNanousd + durationBilledNanousd + serviceBilledNanousd
	cacheWriteNanousdPerMTokens = resolveSnapshotRateFromBilled(cacheWriteTokens, cacheWriteBilledNanousd, cacheWriteNanousdPerMTokens)
	// 免费模型仅豁免模型本身费用；其他服务项费用仍需结算。
	// 结算层会对免费标记整单清零，因此只有整单为 0 才落免费标记。
	ledgerIsFreeModel := isFreeModel && billedNanousd <= 0

	snapshot := map[string]any{
		"platform_model_name":                      platformModelName,
		"routed_binding_code":                      strings.TrimSpace(input.RoutedBindingCode),
		"model_vendor":                             strings.TrimSpace(identity.ModelVendor),
		"model_icon":                               strings.TrimSpace(identity.ModelIcon),
		"provider_protocol":                        providerProtocol,
		"upstream_name":                            strings.TrimSpace(input.UpstreamName),
		"upstream_model_name":                      strings.TrimSpace(input.UpstreamModelName),
		"cache_timeout":                            billingCacheTimeoutSnapshot(providerProtocol, input.CacheTimeout),
		"cache_write_5m_multiplier":                cacheWritePriceMultiplier(cacheWritePriceBasis, providerProtocol, "5m"),
		"cache_write_1h_multiplier":                cacheWritePriceMultiplier(cacheWritePriceBasis, providerProtocol, "1h"),
		"request_speed":                            requestSpeed,
		"usage_speed":                              usageSpeed,
		"billing_speed":                            billingSpeed,
		"request_service_tier":                     requestServiceTier,
		"usage_service_tier":                       usageServiceTier,
		"billing_service_tier":                     billingServiceTier,
		"fast_mode":                                fastMode,
		"rate_multiplier":                          billingRateMultiplierValue(rateMultiplier),
		"billing_mode":                             "usage",
		"pricing_mode":                             pricingMode,
		"duration_billable":                        input.DurationBillable,
		"service_only":                             input.ServiceOnly,
		"is_free_model":                            ledgerIsFreeModel,
		"currency":                                 currency,
		"input_nanousd_per_m_tokens":               inputNanousdPerMTokens,
		"cache_read_nanousd_per_m_tokens":          cacheReadNanousdPerMTokens,
		"cache_write_nanousd_per_m_tokens":         cacheWriteNanousdPerMTokens,
		"output_nanousd_per_m_tokens":              outputNanousdPerMTokens,
		"call_nanousd_per_call":                    callNanousdPerCall,
		"duration_nanousd_per_second":              durationNanousdPerSecond,
		"base_input_nanousd_per_m_tokens":          baseInputNanousdPerMTokens,
		"base_cache_read_nanousd_per_m_tokens":     baseCacheReadNanousdPerMTokens,
		"base_cache_write_nanousd_per_m_tokens":    baseCacheWriteNanousdPerMTokens,
		"base_cache_write_5m_nanousd_per_m_tokens": baseCacheWrite5mNanousdPerMTokens,
		"base_cache_write_1h_nanousd_per_m_tokens": baseCacheWrite1hNanousdPerMTokens,
		"cache_write_5m_nanousd_per_m_tokens":      cacheWrite5mNanousdPerMTokens,
		"cache_write_1h_nanousd_per_m_tokens":      cacheWrite1hNanousdPerMTokens,
		"cache_write_5m_tokens":                    cacheWrite5mTokens,
		"cache_write_1h_tokens":                    cacheWrite1hTokens,
		"base_output_nanousd_per_m_tokens":         baseOutputNanousdPerMTokens,
		"base_call_nanousd_per_call":               baseCallNanousdPerCall,
		"base_duration_nanousd_per_second":         baseDurationNanousdPerSecond,
		"tiered_pricing_json":                      tieredPricingJSON,
		"tiered_from_tokens":                       tieredFromTokens,
		"tiered_up_to_tokens":                      tieredUpToTokens,
		"schedule_pricing_json":                    schedulePricingJSON,
		"schedule_period_name":                     schedulePeriodName,
		"schedule_rate_percent":                    scheduleRatePercent,
		"input_billed_nanousd":                     inputBilledNanousd,
		"cache_read_billed_nanousd":                cacheReadBilledNanousd,
		"cache_write_billed_nanousd":               cacheWriteBilledNanousd,
		"cache_write_5m_billed_nanousd":            calcNanousdByToken(cacheWrite5mTokens, cacheWrite5mNanousdPerMTokens),
		"cache_write_1h_billed_nanousd":            calcNanousdByToken(cacheWrite1hTokens, cacheWrite1hNanousdPerMTokens),
		"output_billed_nanousd":                    outputBilledNanousd,
		"call_billed_nanousd":                      callBilledNanousd,
		"duration_billed_nanousd":                  durationBilledNanousd,
		"upstream_usage":                           upstreamUsageSnapshot(input),
		"server_side_tool_usage":                   normalizeUsageCountMap(input.ServerSideToolUsage),
		"base_service_billed_nanousd":              serviceBilledNanousd,
		"service_items":                            usageServiceItemSnapshots(serviceItems),
	}
	if strings.EqualFold(strings.TrimSpace(input.MediaType), "video") {
		inputImageCount := input.InputImageCount
		if inputImageCount < 0 {
			inputImageCount = 0
		}
		snapshot["media_type"] = "video"
		snapshot["input_image_count"] = inputImageCount
	}
	if usageSource := strings.TrimSpace(input.UsageSource); usageSource != "" {
		snapshot["usage_source"] = usageSource
	}

	snapshotJSON := "{}"
	if raw, marshalErr := json.Marshal(snapshot); marshalErr == nil {
		snapshotJSON = string(raw)
	}

	billingAt := ledgerAt
	usageDateYear, usageDateMonth, usageDateDay := billingAt.Date()
	usageDate := time.Date(usageDateYear, usageDateMonth, usageDateDay, 0, 0, 0, 0, billingAt.Location())

	ledger := &domainbilling.UsageLedger{
		UserID:              input.UserID,
		RefNo:               refNo,
		ConversationID:      input.ConversationID,
		ProviderProtocol:    providerProtocol,
		UpstreamName:        strings.TrimSpace(input.UpstreamName),
		PlatformModelName:   platformModelName,
		RoutedBindingCode:   strings.TrimSpace(input.RoutedBindingCode),
		UpstreamModelName:   strings.TrimSpace(input.UpstreamModelName),
		IsFreeModel:         ledgerIsFreeModel,
		BillingAt:           billingAt,
		UsageDate:           usageDate,
		InputTokens:         input.InputTokens,
		CacheReadTokens:     input.CacheReadTokens,
		CacheWriteTokens:    cacheWriteTokens,
		CacheWrite5mTokens:  cacheWrite5mTokens,
		CacheWrite1hTokens:  cacheWrite1hTokens,
		OutputTokens:        input.OutputTokens,
		ReasoningTokens:     input.ReasoningTokens,
		CallCount:           callCount,
		DurationSeconds:     durationSeconds,
		LatencyMS:           input.LatencyMS,
		UsageSpeed:          billingSpeed,
		ServiceTier:         billingServiceTier,
		BilledCurrency:      currency,
		BilledNanousd:       billedNanousd,
		PricingSnapshotJSON: snapshotJSON,
	}
	return ledger, nil
}

// ListModelPricing 分页查询模型单价，并补充平台模型身份。
func (s *Service) ListModelPricing(ctx context.Context, query string, page int, pageSize int) ([]ModelPricingView, int64, error) {
	offset, limit := pagination.Offset(page, pageSize)
	if s.modelPricingCatalog == nil {
		items, total, err := s.repo.ListModelPricing(ctx, query, offset, limit)
		if err != nil {
			return nil, 0, err
		}
		views, err := s.buildModelPricingViews(ctx, items)
		return views, total, err
	}
	validNames, err := s.modelPricingCatalog.ListActivePlatformModelNames(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, _, err := s.repo.ListModelPricing(ctx, query, 0, 5000)
	if err != nil {
		return nil, 0, err
	}
	filtered := filterModelPricingByPlatformNames(items, validNames)
	views, err := s.buildModelPricingViews(ctx, paginateModelPricing(filtered, offset, limit))
	return views, int64(len(filtered)), err
}

// ListPublicModelPricing 查询用户侧模型选择器使用的结构化价格。
func (s *Service) ListPublicModelPricing(ctx context.Context) (map[string]PublicModelPricing, error) {
	now := time.Now()
	useCache := s.modelPricingCatalog == nil
	if useCache {
		s.publicPricingMu.RLock()
		if s.publicPricingByModel != nil && now.Before(s.publicPricingValidUntil) {
			result := clonePublicModelPricingMap(s.publicPricingByModel)
			s.publicPricingMu.RUnlock()
			return result, nil
		}
		s.publicPricingMu.RUnlock()
	}

	items, _, err := s.repo.ListModelPricing(ctx, "", 0, 5000)
	if err != nil {
		return nil, err
	}
	validNames, err := s.activePlatformModelNames(ctx)
	if err != nil {
		return nil, err
	}
	results := make(map[string]PublicModelPricing, len(items))
	for _, item := range items {
		name := strings.TrimSpace(item.PlatformModelName)
		if name == "" {
			continue
		}
		if validNames != nil {
			if _, ok := validNames[name]; !ok {
				continue
			}
		}
		results[name] = toPublicModelPricing(item)
	}
	if useCache {
		s.publicPricingMu.Lock()
		s.publicPricingByModel = clonePublicModelPricingMap(results)
		s.publicPricingValidUntil = now.Add(publicModelPricingCacheTTL)
		s.publicPricingMu.Unlock()
	}
	return results, nil
}

func clonePublicModelPricingMap(input map[string]PublicModelPricing) map[string]PublicModelPricing {
	if len(input) == 0 {
		return map[string]PublicModelPricing{}
	}
	result := make(map[string]PublicModelPricing, len(input))
	for key, value := range input {
		if len(value.Tiers) > 0 {
			value.Tiers = append([]PublicModelPricingTier(nil), value.Tiers...)
		}
		if len(value.SchedulePeriods) > 0 {
			value.SchedulePeriods = append([]PublicSchedulePeriod(nil), value.SchedulePeriods...)
		}
		result[key] = value
	}
	return result
}

func toPublicModelPricing(item domainbilling.ModelPricing) PublicModelPricing {
	mode := domainbilling.NormalizePricingMode(item.PricingMode)
	result := PublicModelPricing{
		Currency:                textutil.FirstNonEmpty(item.Currency, "USD"),
		IsFree:                  item.IsFree,
		Mode:                    mode,
		InputUSDPerMTokens:      nanousdToUSD(item.InputNanousdPerMTokens),
		CacheReadUSDPerMTokens:  nanousdToUSD(item.CacheReadNanousdPerMTokens),
		CacheWriteUSDPerMTokens: nanousdToUSD(item.CacheWriteNanousdPerMTokens),
		CacheWrite5mMultiplier:  cacheWritePriceMultiplier(item.CacheWritePriceBasis, "anthropic_messages", "5m"),
		CacheWrite1hMultiplier:  cacheWritePriceMultiplier(item.CacheWritePriceBasis, "anthropic_messages", "1h"),
		OutputUSDPerMTokens:     nanousdToUSD(item.OutputNanousdPerMTokens),
		CallUSDPerCall:          nanousdToUSD(item.CallNanousdPerCall),
		DurationUSDPerSecond:    nanousdToUSD(item.DurationNanousdPerSecond),
	}
	if mode == domainbilling.PricingModeTiered {
		tiers, err := parseTieredPricingTiers(item.TieredPricingJSON)
		if err == nil {
			result.Tiers = toPublicModelPricingTiers(tiers)
		}
	}
	if periods, err := parseSchedulePeriods(item.SchedulePricingJSON); err == nil && len(periods) > 0 {
		result.SchedulePeriods = make([]PublicSchedulePeriod, 0, len(periods))
		for _, period := range periods {
			result.SchedulePeriods = append(result.SchedulePeriods, PublicSchedulePeriod{
				Name:        period.Name,
				Weekdays:    append([]int(nil), period.Weekdays...),
				Start:       period.Start,
				End:         period.End,
				RatePercent: period.RatePercent,
			})
		}
		_, offset := time.Now().Zone()
		result.ScheduleUTCOffsetMinutes = offset / 60
	}
	return result
}

func toPublicModelPricingTiers(tiers []tieredPricingTier) []PublicModelPricingTier {
	results := make([]PublicModelPricingTier, 0, len(tiers))
	previousLimit := int64(0)
	for _, tier := range tiers {
		var upToTokens *int64
		if tier.UpToTokens > 0 {
			value := tier.UpToTokens
			upToTokens = &value
		}
		results = append(results, PublicModelPricingTier{
			FromTokens:              previousLimit,
			UpToTokens:              upToTokens,
			InputUSDPerMTokens:      nanousdToUSD(tier.inputNanousdPerMTokens),
			CacheReadUSDPerMTokens:  nanousdToUSD(tier.cacheReadNanousdPerMTokens),
			CacheWriteUSDPerMTokens: nanousdToUSD(tier.cacheWriteNanousdPerMTokens),
			OutputUSDPerMTokens:     nanousdToUSD(tier.outputNanousdPerMTokens),
		})
		if tier.UpToTokens > 0 {
			previousLimit = tier.UpToTokens
		}
	}
	return results
}

func nanousdToUSD(value int64) float64 {
	if value <= 0 {
		return 0
	}
	return float64(value) / 1000000000
}

// UpsertModelPricing 保存模型单价。
func (s *Service) UpsertModelPricing(ctx context.Context, input ModelPricingInput) (*ModelPricingView, error) {
	switch input.CacheWritePriceBasis {
	case "", domainbilling.CacheWritePriceBasisDirect, domainbilling.CacheWritePriceBasisAnthropic5m:
	default:
		return nil, ErrInvalidModelPricing
	}
	platformModelName := strings.TrimSpace(input.PlatformModelName)
	if platformModelName == "" {
		return nil, ErrInvalidModelPricing
	}
	if err := s.ensurePlatformModelExistsForPricing(ctx, platformModelName); err != nil {
		if errors.Is(err, repository.ErrModelNotFound) {
			return nil, ErrInvalidModelPricing
		}
		return nil, err
	}
	pricingMode := domainbilling.NormalizePricingMode(input.PricingMode)
	if pricingMode == domainbilling.PricingModeDuration {
		if s.modelPricingCatalog == nil {
			return nil, ErrInvalidModelPricing
		}
		supported, supportErr := s.modelPricingCatalog.SupportsVideoGeneration(ctx, platformModelName)
		if supportErr != nil {
			return nil, supportErr
		}
		if !supported {
			return nil, ErrInvalidModelPricing
		}
	}
	var inputNanousdPerMTokens int64
	var cacheReadNanousdPerMTokens int64
	var cacheWriteNanousdPerMTokens int64
	var outputNanousdPerMTokens int64
	var callNanousdPerCall int64
	var durationNanousdPerSecond int64
	tieredPricingJSON := "{}"
	switch pricingMode {
	case domainbilling.PricingModeCall:
		callNanousdPerCall = clampNonNegative(input.CallNanousdPerCall)
	case domainbilling.PricingModeDuration:
		durationNanousdPerSecond = clampNonNegative(input.DurationNanousdPerSecond)
	case domainbilling.PricingModeTiered:
		var err error
		tieredPricingJSON, err = normalizeTieredPricingJSON(input.TieredPricingJSON)
		if err != nil {
			return nil, ErrInvalidModelPricing
		}
	default:
		inputNanousdPerMTokens = clampNonNegative(input.InputNanousdPerMTokens)
		cacheReadNanousdPerMTokens = clampNonNegative(input.CacheReadNanousdPerMTokens)
		cacheWriteNanousdPerMTokens = clampNonNegative(input.CacheWriteNanousdPerMTokens)
		outputNanousdPerMTokens = clampNonNegative(input.OutputNanousdPerMTokens)
	}
	schedulePricingJSON, err := normalizeSchedulePricingJSON(input.SchedulePricingJSON)
	if err != nil {
		return nil, ErrInvalidModelPricing
	}
	item, err := s.repo.UpsertModelPricing(ctx, &domainbilling.ModelPricing{
		PlatformModelName:           platformModelName,
		Currency:                    "USD",
		IsFree:                      input.IsFree,
		PricingMode:                 pricingMode,
		InputNanousdPerMTokens:      inputNanousdPerMTokens,
		CacheReadNanousdPerMTokens:  cacheReadNanousdPerMTokens,
		CacheWriteNanousdPerMTokens: cacheWriteNanousdPerMTokens,
		CacheWritePriceBasis:        input.CacheWritePriceBasis,
		OutputNanousdPerMTokens:     outputNanousdPerMTokens,
		CallNanousdPerCall:          callNanousdPerCall,
		DurationNanousdPerSecond:    durationNanousdPerSecond,
		TieredPricingJSON:           tieredPricingJSON,
		SchedulePricingJSON:         schedulePricingJSON,
	})
	if err != nil {
		if errors.Is(err, repository.ErrInvalidInput) || errors.Is(err, repository.ErrModelNotFound) {
			return nil, ErrInvalidModelPricing
		}
		return nil, err
	}
	s.invalidatePublicModelPricingCache()
	view, err := s.buildModelPricingView(ctx, *item)
	if err != nil {
		return nil, err
	}
	return &view, nil
}

func (s *Service) buildUsageServiceItems(ctx context.Context, inputs []ServiceUsageInput) ([]domainbilling.UsageServiceItem, int64, error) {
	if len(inputs) == 0 {
		return []domainbilling.UsageServiceItem{}, 0, nil
	}
	results := make([]domainbilling.UsageServiceItem, 0, len(inputs))
	var total int64
	for _, input := range inputs {
		item, err := s.buildUsageServiceItem(ctx, input)
		if err != nil {
			return nil, 0, err
		}
		results = append(results, item)
		total += item.BilledNanousd
	}
	return results, total, nil
}

func usageServiceItemSnapshots(items []domainbilling.UsageServiceItem) []map[string]any {
	results := make([]map[string]any, 0, len(items))
	for _, item := range items {
		results = append(results, map[string]any{
			"service_code":                        item.ServiceCode,
			"service_name":                        item.ServiceName,
			"platform_model_name":                 item.PlatformModelName,
			"provider_protocol":                   item.ProviderProtocol,
			"cache_timeout":                       item.CacheTimeout,
			"request_speed":                       item.RequestSpeed,
			"usage_speed":                         item.UsageSpeed,
			"billing_speed":                       item.BillingSpeed,
			"request_service_tier":                item.RequestServiceTier,
			"usage_service_tier":                  item.UsageServiceTier,
			"billing_service_tier":                item.BillingServiceTier,
			"fast_mode":                           item.FastMode,
			"rate_multiplier":                     item.RateMultiplier,
			"schedule_period_name":                item.SchedulePeriodName,
			"schedule_rate_percent":               item.ScheduleRatePercent,
			"pricing_mode":                        item.PricingMode,
			"input_tokens":                        item.InputTokens,
			"cache_read_tokens":                   item.CacheReadTokens,
			"cache_write_tokens":                  item.CacheWriteTokens,
			"cache_write_5m_tokens":               item.CacheWrite5mTokens,
			"cache_write_1h_tokens":               item.CacheWrite1hTokens,
			"output_tokens":                       item.OutputTokens,
			"reasoning_tokens":                    item.ReasoningTokens,
			"call_count":                          item.CallCount,
			"duration_seconds":                    item.DurationSeconds,
			"input_nanousd_per_m_tokens":          item.InputNanousdPerMTokens,
			"cache_read_nanousd_per_m_tokens":     item.CacheReadNanousdPerMTokens,
			"cache_write_nanousd_per_m_tokens":    item.CacheWriteNanousdPerMTokens,
			"cache_write_5m_nanousd_per_m_tokens": item.CacheWrite5mNanousdPerMTokens,
			"cache_write_1h_nanousd_per_m_tokens": item.CacheWrite1hNanousdPerMTokens,
			"output_nanousd_per_m_tokens":         item.OutputNanousdPerMTokens,
			"call_nanousd_per_call":               item.CallNanousdPerCall,
			"duration_nanousd_per_second":         item.DurationNanousdPerSecond,
			"tiered_from_tokens":                  item.TieredFromTokens,
			"tiered_up_to_tokens":                 item.TieredUpToTokens,
			"input_billed_nanousd":                item.InputBilledNanousd,
			"cache_read_billed_nanousd":           item.CacheReadBilledNanousd,
			"cache_write_billed_nanousd":          item.CacheWriteBilledNanousd,
			"cache_write_5m_billed_nanousd":       item.CacheWrite5mBilledNanousd,
			"cache_write_1h_billed_nanousd":       item.CacheWrite1hBilledNanousd,
			"output_billed_nanousd":               item.OutputBilledNanousd,
			"call_billed_nanousd":                 item.CallBilledNanousd,
			"duration_billed_nanousd":             item.DurationBilledNanousd,
			"billed_nanousd":                      item.BilledNanousd,
		})
	}
	return results
}

func (s *Service) buildUsageServiceItem(ctx context.Context, input ServiceUsageInput) (domainbilling.UsageServiceItem, error) {
	usageSpeed := normalizeUsageSpeed(input.UsageSpeed)
	requestSpeed := normalizeUsageSpeed(input.RequestSpeed)
	billingSpeed := resolveBillingSpeed(input.ProviderProtocol, usageSpeed, requestSpeed)
	requestServiceTier := normalizeOpenAIServiceTier(input.RequestServiceTier)
	usageServiceTier := normalizeOpenAIServiceTier(input.UsageServiceTier)
	billingServiceTier := resolveBillingServiceTier(input.ProviderProtocol, usageServiceTier)
	fastMode := isAnthropicFastMode(input.ProviderProtocol, usageSpeed, requestSpeed)
	rateMultiplier := resolveUsageRateMultiplier(input.ProviderProtocol, input.PlatformModelName, input.UpstreamModelName, fastMode, billingServiceTier)
	cacheWriteTokens, cacheWrite5mTokens, cacheWrite1hTokens := normalizeCacheWriteTokenBreakdown(
		input.CacheWriteTokens,
		input.CacheWrite5mTokens,
		input.CacheWrite1hTokens,
		input.ProviderProtocol,
		input.CacheTimeout,
	)
	item := domainbilling.UsageServiceItem{
		ServiceCode:        strings.TrimSpace(input.ServiceCode),
		ServiceName:        strings.TrimSpace(input.ServiceName),
		PlatformModelName:  strings.TrimSpace(input.PlatformModelName),
		ProviderProtocol:   strings.TrimSpace(input.ProviderProtocol),
		CacheTimeout:       billingCacheTimeoutSnapshot(input.ProviderProtocol, input.CacheTimeout),
		RequestSpeed:       requestSpeed,
		UsageSpeed:         usageSpeed,
		BillingSpeed:       billingSpeed,
		RequestServiceTier: requestServiceTier,
		UsageServiceTier:   usageServiceTier,
		BillingServiceTier: billingServiceTier,
		FastMode:           fastMode,
		RateMultiplier:     billingRateMultiplierValue(rateMultiplier),
		PricingMode:        domainbilling.PricingModeToken,
		InputTokens:        clampNonNegative(input.InputTokens),
		CacheReadTokens:    clampNonNegative(input.CacheReadTokens),
		CacheWriteTokens:   cacheWriteTokens,
		CacheWrite5mTokens: cacheWrite5mTokens,
		CacheWrite1hTokens: cacheWrite1hTokens,
		OutputTokens:       clampNonNegative(input.OutputTokens),
		ReasoningTokens:    clampNonNegative(input.ReasoningTokens),
		CallCount:          input.CallCount,
	}
	if item.ServiceName == "" {
		item.ServiceName = item.ServiceCode
	}
	if item.CallCount <= 0 {
		item.CallCount = 1
	}

	identity, err := s.resolvePlatformModelIdentity(ctx, item.PlatformModelName)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return item, err
	}
	var pricing *domainbilling.ModelPricing
	resolvedPlatformModelName := strings.TrimSpace(identity.PlatformModelName)
	if resolvedPlatformModelName == "" {
		resolvedPlatformModelName = item.PlatformModelName
	}
	if resolvedPlatformModelName != "" {
		pricing, err = s.repo.GetModelPricing(ctx, resolvedPlatformModelName)
		if err != nil && !errors.Is(err, repository.ErrNotFound) {
			return item, err
		}
	}
	if pricing == nil {
		return item, ErrModelPricingRequired
	}
	if pricing.IsFree {
		return item, nil
	}
	if schedule := resolveSchedulePeriodJSON(pricing.SchedulePricingJSON, time.Now()); schedule != nil {
		rateMultiplier = composeRatePercent(rateMultiplier, schedule.RatePercent)
		item.RateMultiplier = billingRateMultiplierValue(rateMultiplier)
		item.SchedulePeriodName = schedule.Name
		item.ScheduleRatePercent = schedule.RatePercent
	}
	item.PricingMode = domainbilling.NormalizePricingMode(pricing.PricingMode)
	switch item.PricingMode {
	case domainbilling.PricingModeCall:
		item.CallNanousdPerCall = applyRateMultiplier(pricing.CallNanousdPerCall, rateMultiplier)
		item.CallBilledNanousd = item.CallCount * item.CallNanousdPerCall
	case domainbilling.PricingModeDuration:
		item.DurationNanousdPerSecond = applyRateMultiplier(pricing.DurationNanousdPerSecond, rateMultiplier)
		item.DurationBilledNanousd = item.DurationSeconds * item.DurationNanousdPerSecond
	case domainbilling.PricingModeTiered:
		tiers, parseErr := parseTieredPricingTiers(pricing.TieredPricingJSON)
		if parseErr != nil {
			return item, parseErr
		}
		tieredInputTokens := tieredPricingInputTokens(item.InputTokens, item.CacheReadTokens, item.CacheWriteTokens)
		resolvedTier := resolveTieredPricingTier(tieredInputTokens, tiers)
		tier := resolvedTier.tier
		item.TieredFromTokens = resolvedTier.fromTokens
		item.TieredUpToTokens = resolvedTier.upToTokens
		baseInputNanousdPerMTokens := tier.inputNanousdPerMTokens
		baseCacheReadNanousdPerMTokens := tierCacheReadRate(tier)
		baseCacheWriteNanousdPerMTokens := resolveCacheWriteNanousdPerMTokens(
			tierCacheWriteRate(tier),
			pricing.CacheWritePriceBasis,
			input.ProviderProtocol,
			input.CacheTimeout,
		)
		baseCacheWrite5mNanousdPerMTokens := resolveCacheWriteNanousdPerMTokens(
			tierCacheWriteRate(tier),
			pricing.CacheWritePriceBasis,
			input.ProviderProtocol,
			"5m",
		)
		baseCacheWrite1hNanousdPerMTokens := resolveCacheWriteNanousdPerMTokens(
			tierCacheWriteRate(tier),
			pricing.CacheWritePriceBasis,
			input.ProviderProtocol,
			"1h",
		)
		baseOutputNanousdPerMTokens := tier.outputNanousdPerMTokens
		item.InputNanousdPerMTokens = applyRateMultiplier(baseInputNanousdPerMTokens, rateMultiplier)
		item.CacheReadNanousdPerMTokens = applyRateMultiplier(baseCacheReadNanousdPerMTokens, rateMultiplier)
		item.CacheWriteNanousdPerMTokens = applyRateMultiplier(baseCacheWriteNanousdPerMTokens, rateMultiplier)
		item.CacheWrite5mNanousdPerMTokens = applyRateMultiplier(baseCacheWrite5mNanousdPerMTokens, rateMultiplier)
		item.CacheWrite1hNanousdPerMTokens = applyRateMultiplier(baseCacheWrite1hNanousdPerMTokens, rateMultiplier)
		item.OutputNanousdPerMTokens = applyRateMultiplier(baseOutputNanousdPerMTokens, rateMultiplier)
		item.InputBilledNanousd = calcNanousdByToken(item.InputTokens, item.InputNanousdPerMTokens)
		item.CacheReadBilledNanousd = calcNanousdByToken(item.CacheReadTokens, item.CacheReadNanousdPerMTokens)
		item.CacheWriteBilledNanousd = calcCacheWriteBilledNanousd(item.CacheWriteTokens, item.CacheWrite5mTokens, item.CacheWrite1hTokens, item.CacheWriteNanousdPerMTokens, item.CacheWrite5mNanousdPerMTokens, item.CacheWrite1hNanousdPerMTokens)
		item.CacheWrite5mBilledNanousd = calcNanousdByToken(item.CacheWrite5mTokens, item.CacheWrite5mNanousdPerMTokens)
		item.CacheWrite1hBilledNanousd = calcNanousdByToken(item.CacheWrite1hTokens, item.CacheWrite1hNanousdPerMTokens)
		item.CacheWriteNanousdPerMTokens = resolveSnapshotRateFromBilled(item.CacheWriteTokens, item.CacheWriteBilledNanousd, item.CacheWriteNanousdPerMTokens)
		item.OutputBilledNanousd = calcNanousdByToken(item.OutputTokens+item.ReasoningTokens, item.OutputNanousdPerMTokens)
	default:
		baseInputNanousdPerMTokens := pricing.InputNanousdPerMTokens
		baseCacheReadNanousdPerMTokens := pricing.CacheReadNanousdPerMTokens
		baseCacheWriteNanousdPerMTokens := resolveCacheWriteNanousdPerMTokens(
			pricing.CacheWriteNanousdPerMTokens,
			pricing.CacheWritePriceBasis,
			input.ProviderProtocol,
			input.CacheTimeout,
		)
		baseCacheWrite5mNanousdPerMTokens := resolveCacheWriteNanousdPerMTokens(
			pricing.CacheWriteNanousdPerMTokens,
			pricing.CacheWritePriceBasis,
			input.ProviderProtocol,
			"5m",
		)
		baseCacheWrite1hNanousdPerMTokens := resolveCacheWriteNanousdPerMTokens(
			pricing.CacheWriteNanousdPerMTokens,
			pricing.CacheWritePriceBasis,
			input.ProviderProtocol,
			"1h",
		)
		baseOutputNanousdPerMTokens := pricing.OutputNanousdPerMTokens
		item.InputNanousdPerMTokens = applyRateMultiplier(baseInputNanousdPerMTokens, rateMultiplier)
		item.CacheReadNanousdPerMTokens = applyRateMultiplier(baseCacheReadNanousdPerMTokens, rateMultiplier)
		item.CacheWriteNanousdPerMTokens = applyRateMultiplier(baseCacheWriteNanousdPerMTokens, rateMultiplier)
		item.CacheWrite5mNanousdPerMTokens = applyRateMultiplier(baseCacheWrite5mNanousdPerMTokens, rateMultiplier)
		item.CacheWrite1hNanousdPerMTokens = applyRateMultiplier(baseCacheWrite1hNanousdPerMTokens, rateMultiplier)
		item.OutputNanousdPerMTokens = applyRateMultiplier(baseOutputNanousdPerMTokens, rateMultiplier)
		item.InputBilledNanousd = calcNanousdByToken(item.InputTokens, item.InputNanousdPerMTokens)
		item.CacheReadBilledNanousd = calcNanousdByToken(item.CacheReadTokens, item.CacheReadNanousdPerMTokens)
		item.CacheWriteBilledNanousd = calcCacheWriteBilledNanousd(item.CacheWriteTokens, item.CacheWrite5mTokens, item.CacheWrite1hTokens, item.CacheWriteNanousdPerMTokens, item.CacheWrite5mNanousdPerMTokens, item.CacheWrite1hNanousdPerMTokens)
		item.CacheWrite5mBilledNanousd = calcNanousdByToken(item.CacheWrite5mTokens, item.CacheWrite5mNanousdPerMTokens)
		item.CacheWrite1hBilledNanousd = calcNanousdByToken(item.CacheWrite1hTokens, item.CacheWrite1hNanousdPerMTokens)
		item.CacheWriteNanousdPerMTokens = resolveSnapshotRateFromBilled(item.CacheWriteTokens, item.CacheWriteBilledNanousd, item.CacheWriteNanousdPerMTokens)
		item.OutputBilledNanousd = calcNanousdByToken(item.OutputTokens+item.ReasoningTokens, item.OutputNanousdPerMTokens)
	}
	item.BilledNanousd = item.InputBilledNanousd +
		item.CacheReadBilledNanousd +
		item.CacheWriteBilledNanousd +
		item.OutputBilledNanousd +
		item.CallBilledNanousd +
		item.DurationBilledNanousd
	return item, nil
}

// ListUsage 分页查询账本。
func (s *Service) ListUsage(ctx context.Context, userID uint, page int, pageSize int, filter UsageListFilter) ([]domainbilling.UsageLedger, int64, error) {
	offset, limit := pagination.Offset(page, pageSize)
	return s.repo.ListUsageByUser(ctx, userID, repository.UsageListFilter{
		Query:  filter.Query,
		Status: filter.Status,
		Sort:   filter.Sort,
	}, offset, limit)
}

// ListUsageLogs 分页查询管理员调用日志。
func (s *Service) ListUsageLogs(ctx context.Context, page int, pageSize int, filter UsageLogListFilter) ([]domainbilling.UsageLedger, int64, error) {
	offset, limit := pagination.Offset(page, pageSize)
	return s.repo.ListUsageLogs(ctx, repository.UsageLogListFilter{
		Query:             filter.Query,
		PlatformModelName: filter.PlatformModelName,
		BillingMode:       filter.BillingMode,
		UserID:            filter.UserID,
		CreatedFrom:       filter.CreatedFrom,
		CreatedTo:         filter.CreatedTo,
		Sort:              filter.Sort,
	}, offset, limit)
}

// UsageStatisticsFilter 描述管理员仪表盘的用量统计条件。
type UsageStatisticsFilter struct {
	StartDate         time.Time
	EndDate           time.Time
	UserID            uint
	PlatformModelName string
	BillingScope      string
	Section           string
	ModelRankBy       string
	UserRankBy        string
}

// GetUsageStatistics 查询管理员仪表盘使用的全局用量统计。
func (s *Service) GetUsageStatistics(ctx context.Context, filter UsageStatisticsFilter) (domainbilling.UsageStatistics, error) {
	statisticsRepo, ok := s.repo.(repository.UsageStatisticsRepository)
	if !ok {
		return domainbilling.UsageStatistics{}, errors.New("usage statistics repository unavailable")
	}

	startDate := time.Date(filter.StartDate.Year(), filter.StartDate.Month(), filter.StartDate.Day(), 0, 0, 0, 0, filter.StartDate.Location())
	endDate := time.Date(filter.EndDate.Year(), filter.EndDate.Month(), filter.EndDate.Day(), 0, 0, 0, 0, filter.EndDate.Location())
	if endDate.Before(startDate) {
		return domainbilling.UsageStatistics{}, errors.New("invalid usage statistics date range")
	}
	days := int(endDate.Sub(startDate).Hours()/24) + 1
	if days <= 0 || days > 366 {
		return domainbilling.UsageStatistics{}, errors.New("invalid usage statistics date range")
	}
	granularity := usageStatisticsGranularity(days)
	result, err := statisticsRepo.GetUsageStatistics(ctx, repository.UsageStatisticsFilter{
		StartDate:         startDate,
		EndDateExclusive:  endDate.AddDate(0, 0, 1),
		UserID:            filter.UserID,
		PlatformModelName: strings.TrimSpace(filter.PlatformModelName),
		BillingScope:      strings.TrimSpace(filter.BillingScope),
		Granularity:       granularity,
		Section:           strings.TrimSpace(filter.Section),
		ModelRankBy:       strings.TrimSpace(filter.ModelRankBy),
		UserRankBy:        strings.TrimSpace(filter.UserRankBy),
		RankLimit:         10,
	})
	if err != nil {
		return domainbilling.UsageStatistics{}, err
	}
	result.Granularity = granularity
	if strings.TrimSpace(filter.Section) == "" || strings.TrimSpace(filter.Section) == "all" {
		result.Trend = fillUsageStatisticsTrend(result.Trend, startDate, endDate, granularity)
	}
	return result, nil
}

func usageStatisticsGranularity(days int) string {
	if days >= 180 {
		return "month"
	}
	if days > 30 {
		return "week"
	}
	return "day"
}

func fillUsageStatisticsTrend(
	items []domainbilling.UsageStatisticsTrendPoint,
	startDate time.Time,
	endDate time.Time,
	granularity string,
) []domainbilling.UsageStatisticsTrendPoint {
	byPeriod := make(map[string]domainbilling.UsageStatisticsTrendPoint, len(items))
	for _, item := range items {
		byPeriod[item.PeriodStart.Format("2006-01-02")] = item
	}

	current := startDate
	if granularity == "week" {
		daysSinceMonday := (int(startDate.Weekday()) + 6) % 7
		current = startDate.AddDate(0, 0, -daysSinceMonday)
	} else if granularity == "month" {
		current = time.Date(startDate.Year(), startDate.Month(), 1, 0, 0, 0, 0, startDate.Location())
	}
	results := make([]domainbilling.UsageStatisticsTrendPoint, 0, len(items))
	for !current.After(endDate) {
		key := current.Format("2006-01-02")
		if item, exists := byPeriod[key]; exists {
			results = append(results, item)
		} else {
			results = append(results, domainbilling.UsageStatisticsTrendPoint{PeriodStart: current})
		}
		if granularity == "week" {
			current = current.AddDate(0, 0, 7)
		} else if granularity == "month" {
			current = current.AddDate(0, 1, 0)
		} else {
			current = current.AddDate(0, 0, 1)
		}
	}
	return results
}

// ListMonthlyUsage 查询用户月度用量聚合。
func (s *Service) ListMonthlyUsage(ctx context.Context, userID uint, months int) ([]domainbilling.UsageMonthlySummary, error) {
	if months <= 0 {
		months = defaultMonthlyUsageMonths
	}
	if months > maxMonthlyUsageMonths {
		months = maxMonthlyUsageMonths
	}
	items, err := s.repo.ListMonthlyUsageByUser(ctx, userID, months)
	if err != nil {
		return nil, err
	}
	return fillMonthlyUsageSummaries(items, months, time.Now()), nil
}

func fillMonthlyUsageSummaries(items []domainbilling.UsageMonthlySummary, months int, now time.Time) []domainbilling.UsageMonthlySummary {
	if months <= 0 {
		months = defaultMonthlyUsageMonths
	}
	if months > maxMonthlyUsageMonths {
		months = maxMonthlyUsageMonths
	}
	if now.IsZero() {
		now = time.Now()
	}
	location := now.Location()
	currentMonth := time.Date(now.In(location).Year(), now.In(location).Month(), 1, 0, 0, 0, 0, location)
	startMonth := currentMonth.AddDate(0, -(months - 1), 0)

	byMonth := make(map[string]domainbilling.UsageMonthlySummary, len(items))
	for _, item := range items {
		month := item.MonthStartAt.In(location)
		month = time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, location)
		item.MonthStartAt = month
		byMonth[month.Format("2006-01")] = item
	}

	results := make([]domainbilling.UsageMonthlySummary, 0)
	for month := startMonth; !month.After(currentMonth); month = month.AddDate(0, 1, 0) {
		if item, ok := byMonth[month.Format("2006-01")]; ok {
			results = append(results, item)
			continue
		}
		results = append(results, domainbilling.UsageMonthlySummary{MonthStartAt: month})
	}
	return results
}

// ListDailyUsage 查询用户每日用量聚合。
func (s *Service) ListDailyUsage(ctx context.Context, userID uint, days int, now time.Time) ([]domainbilling.UsageDailySummary, error) {
	if days <= 0 {
		days = defaultDailyUsageDays
	}
	if days > maxDailyUsageDays {
		days = maxDailyUsageDays
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	startDate := today.AddDate(0, 0, -(days - 1))
	endDate := today.AddDate(0, 0, 1)

	items, err := s.repo.ListDailyUsageByUser(ctx, userID, startDate, endDate)
	if err != nil {
		return nil, err
	}

	byDate := make(map[string]domainbilling.UsageDailySummary, len(items))
	for _, item := range items {
		byDate[item.UsageDate.Format("2006-01-02")] = item
	}
	results := make([]domainbilling.UsageDailySummary, 0)
	for day := startDate; day.Before(endDate); day = day.AddDate(0, 0, 1) {
		if item, ok := byDate[day.Format("2006-01-02")]; ok {
			results = append(results, item)
			continue
		}
		results = append(results, domainbilling.UsageDailySummary{UsageDate: day})
	}
	return results, nil
}

// ListCurrentCycleDailyUsage 查询当前注册锚定月周期的每日用量聚合。
func (s *Service) ListCurrentCycleDailyUsage(ctx context.Context, userID uint, now time.Time) ([]domainbilling.UsageDailySummary, error) {
	createdAt, err := s.repo.GetUserCreatedAt(ctx, userID)
	if err != nil {
		return nil, err
	}
	start, end := resolveAnchoredMonthlyCycle(createdAt, now)
	return s.listDailyUsageBetween(ctx, userID, start, end)
}

// ListDailyUsageRange 查询用户指定日期区间内的每日用量聚合。
func (s *Service) ListDailyUsageRange(ctx context.Context, userID uint, startDate time.Time, endDate time.Time) ([]domainbilling.UsageDailySummary, error) {
	start := time.Date(startDate.Year(), startDate.Month(), startDate.Day(), 0, 0, 0, 0, startDate.Location())
	end := time.Date(endDate.Year(), endDate.Month(), endDate.Day(), 0, 0, 0, 0, endDate.Location())
	if !end.After(start) {
		end = start.AddDate(0, 0, 1)
	}
	if end.After(start.AddDate(0, 0, 90)) {
		end = start.AddDate(0, 0, 90)
	}
	return s.listDailyUsageBetween(ctx, userID, start, end)
}

func (s *Service) listDailyUsageBetween(ctx context.Context, userID uint, start time.Time, end time.Time) ([]domainbilling.UsageDailySummary, error) {
	items, err := s.repo.ListDailyUsageByUser(ctx, userID, start, end)
	if err != nil {
		return nil, err
	}

	byDate := make(map[string]domainbilling.UsageDailySummary, len(items))
	for _, item := range items {
		byDate[item.UsageDate.Format("2006-01-02")] = item
	}
	results := make([]domainbilling.UsageDailySummary, 0)
	for day := start; day.Before(end); day = day.AddDate(0, 0, 1) {
		if item, ok := byDate[day.Format("2006-01-02")]; ok {
			results = append(results, item)
			continue
		}
		results = append(results, domainbilling.UsageDailySummary{UsageDate: day})
	}
	return results, nil
}

func resolveAnchoredMonthlyCycle(anchor time.Time, now time.Time) (time.Time, time.Time) {
	if now.IsZero() {
		now = time.Now()
	}
	location := now.Location()
	if anchor.IsZero() {
		anchor = now
	}
	anchorDay := time.Date(anchor.In(location).Year(), anchor.In(location).Month(), anchor.In(location).Day(), 0, 0, 0, 0, location)
	today := time.Date(now.In(location).Year(), now.In(location).Month(), now.In(location).Day(), 0, 0, 0, 0, location)
	monthOffset := (today.Year()-anchorDay.Year())*12 + int(today.Month()) - int(anchorDay.Month())
	start := addAnchoredMonths(anchorDay, monthOffset)
	if today.Before(start) {
		monthOffset--
		start = addAnchoredMonths(anchorDay, monthOffset)
	}
	end := addAnchoredMonths(anchorDay, monthOffset+1)
	for !today.Before(end) {
		monthOffset++
		start = end
		end = addAnchoredMonths(anchorDay, monthOffset+1)
	}
	return start, end
}

func addAnchoredMonths(anchor time.Time, monthOffset int) time.Time {
	monthIndex := int(anchor.Month()) - 1 + monthOffset
	year := anchor.Year() + floorDiv(monthIndex, 12)
	month := time.Month(mod(monthIndex, 12) + 1)
	day := anchor.Day()
	if lastDay := lastDayOfMonth(year, month, anchor.Location()); day > lastDay {
		day = lastDay
	}
	return time.Date(year, month, day, 0, 0, 0, 0, anchor.Location())
}

func floorDiv(value int, divisor int) int {
	result := value / divisor
	if value%divisor != 0 && value < 0 {
		result--
	}
	return result
}

func mod(value int, divisor int) int {
	result := value % divisor
	if result < 0 {
		result += divisor
	}
	return result
}

func lastDayOfMonth(year int, month time.Month, location *time.Location) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, location).Day()
}

// GetBillingOverview 查询当前用户计费概览。
func (s *Service) GetBillingOverview(ctx context.Context, userID uint, now time.Time) (*BillingOverview, error) {
	account, err := s.repo.GetOrCreateBillingAccount(ctx, userID)
	if err != nil {
		return nil, err
	}
	total, err := s.repo.SumTotalBilledNanousd(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &BillingOverview{Mode: "usage", Account: toBillingAccountView(account), TotalSpentNanousd: total}, nil
}

// GetBillingAccount 查询或创建当前用户按量余额账户。
func (s *Service) GetBillingAccount(ctx context.Context, userID uint) (*domainbilling.BillingAccount, error) {
	return s.repo.GetOrCreateBillingAccount(ctx, userID)
}

// SetBillingAccountBalance 管理员设置用户按量余额。
func (s *Service) SetBillingAccountBalance(ctx context.Context, input BillingAccountBalanceInput) (*domainbilling.BillingAccount, error) {
	if input.UserID == 0 || input.BalanceUSD < 0 || math.IsNaN(input.BalanceUSD) || math.IsInf(input.BalanceUSD, 0) {
		return nil, ErrInvalidBillingAccountBalance
	}
	return s.repo.SetBillingAccountBalance(ctx, input.UserID, usdToNanousd(input.BalanceUSD), input.RefNo, input.Description)
}

func toBillingAccountView(account *domainbilling.BillingAccount) *BillingAccountView {
	if account == nil {
		return nil
	}
	return &BillingAccountView{
		UserID:         account.UserID,
		Currency:       account.Currency,
		BalanceNanousd: account.BalanceNanousd,
		Status:         account.Status,
		UpdatedAt:      account.UpdatedAt,
	}
}

func calcNanousdByToken(tokens int64, nanousdPerMTokens int64) int64 {
	if tokens <= 0 || nanousdPerMTokens <= 0 {
		return 0
	}
	return (tokens*nanousdPerMTokens + 500000) / 1000000
}

func calcCacheWriteBilledNanousd(totalTokens int64, fiveMinuteTokens int64, oneHourTokens int64, aggregateRate int64, fiveMinuteRate int64, oneHourRate int64) int64 {
	if totalTokens <= 0 {
		return 0
	}
	if fiveMinuteTokens <= 0 && oneHourTokens <= 0 {
		return calcNanousdByToken(totalTokens, aggregateRate)
	}
	return calcNanousdByToken(fiveMinuteTokens, fiveMinuteRate) + calcNanousdByToken(oneHourTokens, oneHourRate)
}

func resolveSnapshotRateFromBilled(tokens int64, billedNanousd int64, fallbackRate int64) int64 {
	if tokens <= 0 || billedNanousd <= 0 {
		return fallbackRate
	}
	return (billedNanousd*1000000 + tokens/2) / tokens
}

func cacheWritePriceMultiplier(priceBasis, providerProtocol, cacheTimeout string) float64 {
	return nanousdToUSD(resolveCacheWriteNanousdPerMTokens(1_000_000_000, priceBasis, providerProtocol, cacheTimeout))
}

func resolveCacheWriteNanousdPerMTokens(configuredRate int64, priceBasis string, providerProtocol string, cacheTimeout string) int64 {
	if priceBasis == domainbilling.CacheWritePriceBasisDirect || strings.TrimSpace(providerProtocol) != "anthropic_messages" {
		return configuredRate
	}
	if configuredRate <= 0 {
		return 0
	}
	if priceBasis == domainbilling.CacheWritePriceBasisAnthropic5m {
		if normalizeAnthropicCacheTimeout(cacheTimeout) == "1h" {
			return configuredRate * 8 / 5
		}
		return configuredRate
	}
	switch normalizeAnthropicCacheTimeout(cacheTimeout) {
	case "1h":
		return configuredRate * 2
	default:
		return configuredRate * 5 / 4
	}
}

func normalizeCacheWriteTokenBreakdown(totalTokens int64, fiveMinuteTokens int64, oneHourTokens int64, providerProtocol string, cacheTimeout string) (int64, int64, int64) {
	totalTokens = clampNonNegative(totalTokens)
	fiveMinuteTokens = clampNonNegative(fiveMinuteTokens)
	oneHourTokens = clampNonNegative(oneHourTokens)
	if strings.TrimSpace(providerProtocol) != "anthropic_messages" {
		return totalTokens, 0, 0
	}
	splitTokens := fiveMinuteTokens + oneHourTokens
	if splitTokens > totalTokens {
		totalTokens = splitTokens
	}
	remainder := totalTokens - splitTokens
	if remainder <= 0 {
		return totalTokens, fiveMinuteTokens, oneHourTokens
	}
	if normalizeAnthropicCacheTimeout(cacheTimeout) == "1h" {
		oneHourTokens += remainder
	} else {
		fiveMinuteTokens += remainder
	}
	return totalTokens, fiveMinuteTokens, oneHourTokens
}

func applyRateMultiplier(rate int64, multiplier billingRateMultiplier) int64 {
	if rate <= 0 {
		return 0
	}
	multiplier = normalizeBillingRateMultiplier(multiplier)
	if multiplier.Numerator == multiplier.Denominator {
		return rate
	}
	return (rate*multiplier.Numerator + multiplier.Denominator/2) / multiplier.Denominator
}

func normalizeBillingRateMultiplier(multiplier billingRateMultiplier) billingRateMultiplier {
	if multiplier.Numerator <= 0 || multiplier.Denominator <= 0 {
		return billingRateMultiplier{Numerator: 1, Denominator: 1}
	}
	return multiplier
}

func billingRateMultiplierValue(multiplier billingRateMultiplier) float64 {
	multiplier = normalizeBillingRateMultiplier(multiplier)
	return float64(multiplier.Numerator) / float64(multiplier.Denominator)
}

func resolveUsageRateMultiplier(providerProtocol string, platformModelName string, upstreamModelName string, fastMode bool, billingServiceTier string) billingRateMultiplier {
	if fastMode {
		return billingRateMultiplier{Numerator: 6, Denominator: 1}
	}
	if !isOpenAIProviderProtocol(providerProtocol) {
		return billingRateMultiplier{Numerator: 1, Denominator: 1}
	}
	switch normalizeOpenAIServiceTier(billingServiceTier) {
	case "flex":
		return billingRateMultiplier{Numerator: 1, Denominator: 2}
	case "priority":
		if isGPT55Series(platformModelName) || isGPT55Series(upstreamModelName) {
			return billingRateMultiplier{Numerator: 5, Denominator: 2}
		}
		return billingRateMultiplier{Numerator: 2, Denominator: 1}
	default:
		return billingRateMultiplier{Numerator: 1, Denominator: 1}
	}
}

func isOpenAIProviderProtocol(providerProtocol string) bool {
	switch strings.TrimSpace(providerProtocol) {
	case "openai_chat_completions", "openai_responses":
		return true
	default:
		return false
	}
}

func isGPT55Series(modelName string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(modelName)), "gpt-5.5")
}

func normalizeUsageSpeed(value string) string {
	return strings.TrimSpace(strings.ToLower(value))
}

func resolveBillingSpeed(providerProtocol string, usageSpeed string, requestSpeed string) string {
	if strings.TrimSpace(providerProtocol) != "anthropic_messages" {
		return ""
	}
	if usageSpeed != "" {
		return normalizeUsageSpeed(usageSpeed)
	}
	return normalizeUsageSpeed(requestSpeed)
}

func normalizeOpenAIServiceTier(value string) string {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case "default", "flex", "priority":
		return strings.TrimSpace(strings.ToLower(value))
	default:
		return ""
	}
}

func resolveBillingServiceTier(providerProtocol string, usageServiceTier string) string {
	if !isOpenAIProviderProtocol(providerProtocol) {
		return ""
	}
	if usageServiceTier != "" {
		return normalizeOpenAIServiceTier(usageServiceTier)
	}
	return "default"
}

func isAnthropicFastMode(providerProtocol string, usageSpeed string, requestSpeed string) bool {
	if strings.TrimSpace(providerProtocol) != "anthropic_messages" {
		return false
	}
	usageSpeed = normalizeUsageSpeed(usageSpeed)
	requestSpeed = normalizeUsageSpeed(requestSpeed)
	if usageSpeed != "" {
		return usageSpeed == "fast"
	}
	return requestSpeed == "fast"
}

func normalizeAnthropicCacheTimeout(value string) string {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case "1h":
		return "1h"
	default:
		return "5m"
	}
}

func billingCacheTimeoutSnapshot(providerProtocol string, cacheTimeout string) string {
	if strings.TrimSpace(providerProtocol) != "anthropic_messages" {
		return ""
	}
	return normalizeAnthropicCacheTimeout(cacheTimeout)
}

func tierUpperLimit(limit int64) *int64 {
	if limit <= 0 {
		return nil
	}
	value := limit
	return &value
}

func tierCacheReadRate(tier tieredPricingTier) int64 {
	return tier.cacheReadNanousdPerMTokens
}

func tierCacheWriteRate(tier tieredPricingTier) int64 {
	return tier.cacheWriteNanousdPerMTokens
}

func resolveTieredPricingTier(inputTokens int64, tiers []tieredPricingTier) resolvedTieredPricingTier {
	if len(tiers) == 0 {
		return resolvedTieredPricingTier{}
	}
	previousLimit := int64(0)
	lastFromTokens := int64(0)
	for _, tier := range tiers {
		if tier.UpToTokens <= 0 || inputTokens <= tier.UpToTokens {
			return resolvedTieredPricingTier{
				tier:       tier,
				fromTokens: previousLimit,
				upToTokens: tierUpperLimit(tier.UpToTokens),
			}
		}
		lastFromTokens = previousLimit
		previousLimit = tier.UpToTokens
	}
	lastTier := tiers[len(tiers)-1]
	return resolvedTieredPricingTier{
		tier:       lastTier,
		fromTokens: lastFromTokens,
		upToTokens: nil,
	}
}

func tieredPricingInputTokens(inputTokens int64, cacheReadTokens int64, cacheWriteTokens int64) int64 {
	return clampNonNegative(inputTokens) + clampNonNegative(cacheReadTokens) + clampNonNegative(cacheWriteTokens)
}

func normalizeTieredPricingJSON(raw string) (string, error) {
	tiers, err := parseTieredPricingTiers(raw)
	if err != nil {
		return "", err
	}
	normalized := tieredPricingConfig{Tiers: tiers}
	payload, err := json.Marshal(normalized)
	if err != nil {
		return "", err
	}
	return string(payload), nil
}

func parseTieredPricingTiers(raw string) ([]tieredPricingTier, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = "{}"
	}
	var config tieredPricingConfig
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		return nil, err
	}
	if len(config.Tiers) == 0 || len(config.Tiers) > 100 {
		return nil, repository.ErrInvalidInput
	}
	previousLimit := int64(0)
	for index := range config.Tiers {
		tier := &config.Tiers[index]
		if tier.UpToTokens > 0 {
			if tier.UpToTokens <= previousLimit {
				return nil, repository.ErrInvalidInput
			}
			previousLimit = tier.UpToTokens
		}
		tier.inputNanousdPerMTokens = usdToNanousd(tier.InputUSDPerMTokens)
		tier.cacheReadNanousdPerMTokens = usdToNanousd(tier.CacheReadUSDPerMTokens)
		tier.cacheWriteNanousdPerMTokens = usdToNanousd(tier.CacheWriteUSDPerMTokens)
		tier.outputNanousdPerMTokens = usdToNanousd(tier.OutputUSDPerMTokens)
	}
	return config.Tiers, nil
}

func usdToNanousd(value float64) int64 {
	if value <= 0 {
		return 0
	}
	return int64(math.Round(value * 1000000000))
}

// resolvePlatformModelIdentity 解析平台模型的稳定身份。
func (s *Service) resolvePlatformModelIdentity(ctx context.Context, platformModelName string) (PlatformModelIdentity, error) {
	name := strings.TrimSpace(platformModelName)
	if name == "" {
		return PlatformModelIdentity{}, repository.ErrNotFound
	}
	if s != nil && s.platformModelIdentityResolver != nil {
		identity, err := s.platformModelIdentityResolver.ResolvePlatformModelIdentity(ctx, name)
		if err != nil {
			if errors.Is(err, repository.ErrModelNotFound) {
				return PlatformModelIdentity{}, repository.ErrNotFound
			}
			return PlatformModelIdentity{}, err
		}
		identity.PlatformModelName = strings.TrimSpace(identity.PlatformModelName)
		if identity.PlatformModelName == "" {
			identity.PlatformModelName = name
		}
		return identity, nil
	}
	return PlatformModelIdentity{
		PlatformModelName: name,
	}, nil
}

func (s *Service) getResolvedModelPricing(ctx context.Context, platformModelName string) (*domainbilling.ModelPricing, error) {
	identity, err := s.resolvePlatformModelIdentity(ctx, platformModelName)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(identity.PlatformModelName)
	if name == "" {
		return nil, repository.ErrNotFound
	}
	return s.repo.GetModelPricing(ctx, name)
}

func (s *Service) activePlatformModelNames(ctx context.Context) (map[string]struct{}, error) {
	if s == nil || s.modelPricingCatalog == nil {
		return nil, nil
	}
	return s.modelPricingCatalog.ListActivePlatformModelNames(ctx)
}

func (s *Service) ensurePlatformModelExistsForPricing(ctx context.Context, platformModelName string) error {
	validNames, err := s.activePlatformModelNames(ctx)
	if err != nil {
		return err
	}
	if validNames == nil {
		return nil
	}
	if _, ok := validNames[strings.TrimSpace(platformModelName)]; !ok {
		return repository.ErrModelNotFound
	}
	return nil
}

// buildModelPricingViews 补充模型单价对应的平台模型身份。
func (s *Service) buildModelPricingViews(ctx context.Context, items []domainbilling.ModelPricing) ([]ModelPricingView, error) {
	results := make([]ModelPricingView, 0, len(items))
	for _, item := range items {
		view, err := s.buildModelPricingView(ctx, item)
		if err != nil {
			return nil, err
		}
		results = append(results, view)
	}
	return results, nil
}

func (s *Service) buildModelPricingView(ctx context.Context, item domainbilling.ModelPricing) (ModelPricingView, error) {
	identity, err := s.resolvePlatformModelIdentity(ctx, item.PlatformModelName)
	if err != nil {
		return ModelPricingView{}, err
	}
	return ModelPricingView{
		ModelPricing: item,
		ModelVendor:  identity.ModelVendor,
		ModelIcon:    identity.ModelIcon,
	}, nil
}

func filterModelPricingByPlatformNames(items []domainbilling.ModelPricing, validNames map[string]struct{}) []domainbilling.ModelPricing {
	if validNames == nil {
		return items
	}
	results := make([]domainbilling.ModelPricing, 0, len(items))
	for _, item := range items {
		if _, ok := validNames[strings.TrimSpace(item.PlatformModelName)]; !ok {
			continue
		}
		results = append(results, item)
	}
	return results
}

func paginateModelPricing(items []domainbilling.ModelPricing, offset int, limit int) []domainbilling.ModelPricing {
	if len(items) == 0 || offset >= len(items) {
		return []domainbilling.ModelPricing{}
	}
	end := offset + limit
	if end > len(items) {
		end = len(items)
	}
	return items[offset:end]
}

func clampNonNegative(value int64) int64 {
	if value < 0 {
		return 0
	}
	return value
}

func normalizeUsageCountMap(items map[string]int64) map[string]int64 {
	if len(items) == 0 {
		return map[string]int64{}
	}
	result := make(map[string]int64, len(items))
	for key, value := range items {
		normalizedKey := strings.TrimSpace(key)
		if normalizedKey == "" || value <= 0 {
			continue
		}
		result[normalizedKey] += value
	}
	if len(result) == 0 {
		return map[string]int64{}
	}
	return result
}
