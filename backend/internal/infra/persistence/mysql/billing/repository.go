package billing

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/pkg/textutil"

	domainbilling "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/billing"
	domainuser "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/user"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/dberror"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/models"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repo 封装计费数据访问。
type Repo struct {
	db *gorm.DB
}

// NewRepo 创建仓储。
func NewRepo(db *gorm.DB) *Repo {
	return &Repo{db: db}
}

func (r *Repo) pricingModeExpression() string {
	return "COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(NULLIF(pricing_snapshot_json, ''), '$.pricing_mode')), ''), 'token')"
}
func (r *Repo) usageDayKeyExpression() string   { return "DATE_FORMAT(usage_date, '%Y-%m-%d')" }
func (r *Repo) usageMonthKeyExpression() string { return "DATE_FORMAT(usage_date, '%Y-%m-01')" }
func (r *Repo) usageWeekKeyExpression() string {
	return "DATE_FORMAT(DATE_SUB(usage_date, INTERVAL WEEKDAY(usage_date) DAY), '%Y-%m-%d')"
}
func (r *Repo) serviceOnlyUsageExpression() string {
	return `COALESCE(JSON_UNQUOTE(JSON_EXTRACT(NULLIF(pricing_snapshot_json, ''), '$.service_only')) = 'true',
 JSON_UNQUOTE(JSON_EXTRACT(NULLIF(pricing_snapshot_json, ''), '$.service_items[0].service_code')) IN ('title','labels','compact'), FALSE)`
}

// AddUsage 写入账本。带运行级幂等键的重试回读首次提交的账本，不重复入账。
func (r *Repo) AddUsage(ctx context.Context, usage *domainbilling.UsageLedger) error {
	if usage == nil {
		return nil
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		restored, err := restoreUsageLedgerByRefNo(tx, usage)
		if err != nil || restored {
			return err
		}
		record := toModelUsageLedger(usage)
		return dberror.Translate(tx.Create(&record).Error)
	})
}

// restoreUsageLedgerByRefNo 按运行级幂等键回读已提交的账本：命中时用首次入账的权威内容覆盖
// usage 并返回 true。没有幂等键的账本不参与幂等，直接返回 false。
func restoreUsageLedgerByRefNo(tx *gorm.DB, usage *domainbilling.UsageLedger) (bool, error) {
	refNo := strings.TrimSpace(usage.RefNo)
	if usage.UserID == 0 || refNo == "" {
		return false, nil
	}
	var existing models.UsageLedger
	err := tx.Where("user_id = ? AND ref_no = ?", usage.UserID, refNo).First(&existing).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, dberror.Translate(err)
	}
	*usage = toDomainUsageLedger(existing)
	return true, nil
}

// AddUsageAndSettleBalance 写入真实用量，并消费对应的预算预留。
func (r *Repo) AddUsageAndSettleBalance(ctx context.Context, usage *domainbilling.UsageLedger, reservation *domainbilling.UsageBalanceReservation) error {
	if usage == nil {
		return nil
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		record := toModelUsageLedger(usage)
		chargeNanousd := usage.BilledNanousd
		if usage.IsFreeModel || chargeNanousd <= 0 {
			chargeNanousd = 0
		}
		account, err := getOrCreateBillingAccountForUpdate(tx, usage.UserID)
		if err != nil {
			return err
		}
		reservationRow, alreadySettled, err := getUsageReservationForSettlement(tx, usage.UserID, reservation)
		if err != nil {
			return err
		}
		if reservationRow != nil && reservationRow.Mode != "usage" {
			return repository.ErrConflict
		}
		if alreadySettled {
			return restoreSettledUsageLedger(tx, reservationRow.UsageLedgerID, usage)
		}
		// 无预留的结算（免费模型）没有预留状态机可依赖，靠账本幂等键识别重试；账户行锁已串行化同一用户的写入。
		if reservationRow == nil {
			if restored, err := restoreUsageLedgerByRefNo(tx, usage); err != nil || restored {
				return err
			}
		}

		nextBalance := account.BalanceNanousd - chargeNanousd
		record.BalanceAfterNanousd = &nextBalance
		if err := tx.Create(&record).Error; err != nil {
			return dberror.Translate(err)
		}
		if chargeNanousd > 0 {
			if err := tx.Model(account).Updates(map[string]any{
				"balance_nanousd": gorm.Expr("balance_nanousd - ?", chargeNanousd),
				"currency":        "USD",
				"status":          "active",
			}).Error; err != nil {
				return dberror.Translate(err)
			}
			transaction := models.BalanceTransaction{
				AccountID:           account.ID,
				UserID:              usage.UserID,
				Type:                domainbilling.BalanceTransactionTypeUsage,
				AmountNanousd:       -chargeNanousd,
				BalanceAfterNanousd: nextBalance,
				RefType:             "usage_ledger",
				RefID:               record.ID,
				RefNo:               reservationRefNo(reservation),
				Description:         "按量模型用量扣费",
			}
			if err := tx.Create(&transaction).Error; err != nil {
				return dberror.Translate(err)
			}
		}
		return settleUsageReservation(tx, reservationRow, record.ID)
	})
}

func reservationRefNo(reservation *domainbilling.UsageBalanceReservation) string {
	if reservation == nil {
		return ""
	}
	return strings.TrimSpace(reservation.RefNo)
}

// restoreSettledUsageLedger 在幂等重试时返回首次结算的权威账本内容。
func restoreSettledUsageLedger(tx *gorm.DB, usageLedgerID uint, usage *domainbilling.UsageLedger) error {
	if usageLedgerID == 0 || usage == nil {
		return repository.ErrConflict
	}
	var existing models.UsageLedger
	if err := tx.First(&existing, usageLedgerID).Error; err != nil {
		return dberror.Translate(err)
	}
	restored := toDomainUsageLedger(existing)
	*usage = restored
	return nil
}

// GetOrCreateBillingAccount 查询或创建用户按量余额账户。
func (r *Repo) GetOrCreateBillingAccount(ctx context.Context, userID uint) (*domainbilling.BillingAccount, error) {
	if userID == 0 {
		return nil, repository.ErrInvalidInput
	}
	var result *domainbilling.BillingAccount
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		account, err := getOrCreateBillingAccountForUpdate(tx, userID)
		if err != nil {
			return err
		}
		domain := toDomainBillingAccount(*account)
		result = &domain
		return nil
	})
	return result, err
}

// ListBillingAccountsByUserIDs 批量查询用户按量余额账户。
func (r *Repo) ListBillingAccountsByUserIDs(ctx context.Context, userIDs []uint) ([]domainbilling.BillingAccount, error) {
	if len(userIDs) == 0 {
		return []domainbilling.BillingAccount{}, nil
	}
	items := make([]models.BillingAccount, 0, len(userIDs))
	if err := r.db.WithContext(ctx).
		Where("user_id IN ?", userIDs).
		Find(&items).Error; err != nil {
		return nil, dberror.Translate(err)
	}
	results := make([]domainbilling.BillingAccount, 0, len(items))
	for _, item := range items {
		results = append(results, toDomainBillingAccount(item))
	}
	return results, nil
}

// SetBillingAccountBalance 设置用户按量余额并记录余额流水。
func (r *Repo) SetBillingAccountBalance(ctx context.Context, userID uint, balanceNanousd int64, refNo string, description string) (*domainbilling.BillingAccount, error) {
	if userID == 0 || balanceNanousd < 0 {
		return nil, repository.ErrInvalidInput
	}
	var result domainbilling.BillingAccount
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		account, err := getOrCreateBillingAccountForUpdate(tx, userID)
		if err != nil {
			return err
		}
		amount := balanceNanousd - account.BalanceNanousd
		if err := tx.Model(account).Updates(map[string]any{
			"balance_nanousd": balanceNanousd,
			"currency":        "USD",
			"status":          "active",
		}).Error; err != nil {
			return dberror.Translate(err)
		}
		if amount != 0 {
			transaction := models.BalanceTransaction{
				AccountID:           account.ID,
				UserID:              userID,
				Type:                domainbilling.BalanceTransactionTypeAdminSet,
				AmountNanousd:       amount,
				BalanceAfterNanousd: balanceNanousd,
				RefType:             "admin",
				RefNo:               strings.TrimSpace(refNo),
				Description:         textutil.FirstNonEmpty(strings.TrimSpace(description), "管理员设置余额"),
			}
			if err := tx.Create(&transaction).Error; err != nil {
				return dberror.Translate(err)
			}
		}
		if err := tx.Where("id = ?", account.ID).First(account).Error; err != nil {
			return dberror.Translate(err)
		}
		result = toDomainBillingAccount(*account)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// GetBillingPrepaidAmountNanousd 查询兼容旧设置键对应的单次风险预算。
func (r *Repo) GetBillingPrepaidAmountNanousd(ctx context.Context) (int64, error) {
	var item models.SystemSetting
	if err := r.db.WithContext(ctx).
		Where("namespace = ? AND `key` = ?", "billing", "prepaid_amount_usd").
		First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, nil
		}
		return 0, dberror.Translate(err)
	}
	value := strings.TrimSpace(item.Value)
	if value == "" {
		return 0, nil
	}
	amount, err := strconv.ParseFloat(value, 64)
	if err != nil || amount < 0 || math.IsNaN(amount) || math.IsInf(amount, 0) {
		return 0, repository.ErrInvalidInput
	}
	return int64(math.Round(amount * 1000000000)), nil
}

// GetModelPricing 查询模型计费配置。
func (r *Repo) GetModelPricing(ctx context.Context, platformModelName string) (*domainbilling.ModelPricing, error) {
	var item models.ModelPricing
	if err := r.db.WithContext(ctx).
		Where("platform_model_name = ?", strings.TrimSpace(platformModelName)).
		First(&item).Error; err != nil {
		return nil, dberror.Translate(err)
	}
	result := toDomainModelPricing(item)
	return &result, nil
}

// ListModelPricing 分页查询模型单价。
func (r *Repo) ListModelPricing(ctx context.Context, query string, offset int, limit int) ([]domainbilling.ModelPricing, int64, error) {
	items := make([]models.ModelPricing, 0)
	var total int64

	dbq := r.db.WithContext(ctx).Model(&models.ModelPricing{})
	if keyword := strings.TrimSpace(query); keyword != "" {
		like := "%" + strings.ToLower(keyword) + "%"
		dbq = dbq.Where("LOWER(platform_model_name) LIKE ?", like)
	}

	if err := dbq.Count(&total).Error; err != nil {
		return nil, 0, dberror.Translate(err)
	}
	if err := dbq.Order("platform_model_name ASC, id ASC").Offset(offset).Limit(limit).Find(&items).Error; err != nil {
		return nil, 0, dberror.Translate(err)
	}

	results := make([]domainbilling.ModelPricing, 0, len(items))
	for _, item := range items {
		results = append(results, toDomainModelPricing(item))
	}
	return results, total, nil
}

// UpsertModelPricing 按平台模型名保存模型单价。
func (r *Repo) UpsertModelPricing(ctx context.Context, item *domainbilling.ModelPricing) (*domainbilling.ModelPricing, error) {
	if item == nil {
		return nil, repository.ErrInvalidInput
	}
	platformModelName := strings.TrimSpace(item.PlatformModelName)
	if platformModelName == "" {
		return nil, repository.ErrInvalidInput
	}

	var record models.ModelPricing
	err := r.db.WithContext(ctx).Where("platform_model_name = ?", platformModelName).First(&record).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, dberror.Translate(err)
	}

	updates := map[string]any{
		"platform_model_name":              platformModelName,
		"currency":                         normalizeCurrency(item.Currency),
		"is_free":                          item.IsFree,
		"pricing_mode":                     domainbilling.NormalizePricingMode(item.PricingMode),
		"input_nanousd_per_m_tokens":       clampNonNegative(item.InputNanousdPerMTokens),
		"cache_read_nanousd_per_m_tokens":  clampNonNegative(item.CacheReadNanousdPerMTokens),
		"cache_write_nanousd_per_m_tokens": clampNonNegative(item.CacheWriteNanousdPerMTokens),
		"cache_write_price_basis":          item.CacheWritePriceBasis,
		"output_nanousd_per_m_tokens":      clampNonNegative(item.OutputNanousdPerMTokens),
		"call_nanousd_per_call":            clampNonNegative(item.CallNanousdPerCall),
		"duration_nanousd_per_second":      clampNonNegative(item.DurationNanousdPerSecond),
		"tiered_pricing_json":              strings.TrimSpace(item.TieredPricingJSON),
		"schedule_pricing_json":            emptyJSONObject(item.SchedulePricingJSON),
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		record = models.ModelPricing{
			PlatformModelName: platformModelName,
		}
		if err := r.db.WithContext(ctx).Create(&record).Error; err != nil {
			return nil, dberror.Translate(err)
		}
	}
	if err := r.db.WithContext(ctx).Model(&record).Updates(updates).Error; err != nil {
		return nil, dberror.Translate(err)
	}
	if err := r.db.WithContext(ctx).Where("platform_model_name = ?", platformModelName).First(&record).Error; err != nil {
		return nil, dberror.Translate(err)
	}
	result := toDomainModelPricing(record)
	return &result, nil
}

// ListUsageByUser 分页查询账本。
func (r *Repo) ListUsageByUser(ctx context.Context, userID uint, filter repository.UsageListFilter, offset int, limit int) ([]domainbilling.UsageLedger, int64, error) {
	items := make([]usageLedgerListRow, 0)
	var total int64
	query := r.db.WithContext(ctx).Model(&models.UsageLedger{}).Where("user_id = ?", userID)
	if search := strings.TrimSpace(filter.Query); search != "" {
		like := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(platform_model_name) LIKE ?", like)
	}
	switch strings.TrimSpace(filter.Status) {
	case "free":
		query = query.Where("is_free_model = ?", true)
	case "billable":
		query = query.Where("is_free_model = ?", false)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, dberror.Translate(err)
	}
	order := "usage_date DESC, id DESC"
	switch strings.TrimSpace(filter.Sort) {
	case "oldest":
		order = "usage_date ASC, id ASC"
	case "tokens_desc":
		order = "(input_tokens + cache_read_tokens + cache_write_tokens + output_tokens + reasoning_tokens) DESC, id DESC"
	case "cost_desc":
		order = "billed_nanousd DESC, id DESC"
	case "latency_desc":
		order = "latency_ms DESC, id DESC"
	}
	if err := selectUsageLedgerRows(query).
		Order(order).
		Offset(offset).
		Limit(limit).
		Find(&items).Error; err != nil {
		return nil, 0, dberror.Translate(err)
	}
	results := make([]domainbilling.UsageLedger, 0, len(items))
	for _, item := range items {
		results = append(results, toDomainUsageLedgerRow(item))
	}
	return results, total, nil
}

// ListUsageLogs 分页查询管理员调用日志。
func (r *Repo) ListUsageLogs(ctx context.Context, filter repository.UsageLogListFilter, offset int, limit int) ([]domainbilling.UsageLedger, int64, error) {
	items := make([]usageLedgerListRow, 0)
	var total int64
	query := r.db.WithContext(ctx).Model(&models.UsageLedger{})
	if filter.UserID > 0 {
		query = query.Where("user_id = ?", filter.UserID)
	}
	if search := strings.TrimSpace(filter.Query); search != "" {
		like := "%" + strings.ToLower(search) + "%"
		// 账本 ref_no 即生成 run 的 run_id：错误 ID（发起请求的 ID）经 run 精确关联到对应调用，
		// 运行 ID 本身也可直接搜索。
		runsByRequestID := r.db.WithContext(ctx).Model(&models.ConversationRun{}).Select("run_id").Where("request_id = ?", search)
		query = query.Where(
			"LOWER(platform_model_name) LIKE ? OR LOWER(upstream_model_name) LIKE ? OR LOWER(upstream_name) LIKE ? OR LOWER(routed_binding_code) LIKE ? OR LOWER(provider_protocol) LIKE ? OR ref_no = ? OR ref_no IN (?)",
			like,
			like,
			like,
			like,
			like,
			search,
			runsByRequestID,
		)
	}
	if platformModelName := strings.TrimSpace(filter.PlatformModelName); platformModelName != "" {
		query = query.Where("platform_model_name = ?", platformModelName)
	}
	switch strings.TrimSpace(filter.BillingMode) {
	case "free":
		query = query.Where("is_free_model = ?", true)
	case "token", "call", "duration", "tiered":
		query = query.Where("is_free_model = ?", false)
		query = query.Where(r.pricingModeExpression()+" = ?", strings.TrimSpace(filter.BillingMode))
	}
	if filter.CreatedFrom != nil {
		query = query.Where("created_at >= ?", *filter.CreatedFrom)
	}
	if filter.CreatedTo != nil {
		query = query.Where("created_at <= ?", *filter.CreatedTo)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, dberror.Translate(err)
	}
	order := "created_at DESC, id DESC"
	switch strings.TrimSpace(filter.Sort) {
	case "created_asc":
		order = "created_at ASC, id ASC"
	case "tokens_desc":
		order = "(input_tokens + cache_read_tokens + cache_write_tokens + output_tokens + reasoning_tokens) DESC, id DESC"
	case "cost_desc":
		order = "billed_nanousd DESC, id DESC"
	case "latency_desc":
		order = "latency_ms DESC, id DESC"
	}
	if err := selectUsageLedgerRows(query).
		Order(order).
		Offset(offset).
		Limit(limit).
		Find(&items).Error; err != nil {
		return nil, 0, dberror.Translate(err)
	}
	results := make([]domainbilling.UsageLedger, 0, len(items))
	for _, item := range items {
		results = append(results, toDomainUsageLedgerRow(item))
	}
	return results, total, nil
}

type usageLedgerListRow struct {
	models.UsageLedger
	ResolvedBalanceAfterNanousd *int64 `gorm:"column:resolved_balance_after_nanousd"`
}

func selectUsageLedgerRows(query *gorm.DB) *gorm.DB {
	return query.Select(
		`billing_usage_ledgers.*,
		COALESCE(
			billing_usage_ledgers.balance_after_nanousd,
			(
				SELECT balance_after_nanousd
				FROM billing_balance_transactions
				WHERE ref_type = ?
					AND type = ?
					AND ref_id = billing_usage_ledgers.id
				ORDER BY id DESC
				LIMIT 1
			)
		) AS resolved_balance_after_nanousd`,
		"usage_ledger",
		domainbilling.BalanceTransactionTypeUsage,
	)
}

func toDomainUsageLedgerRow(item usageLedgerListRow) domainbilling.UsageLedger {
	item.UsageLedger.BalanceAfterNanousd = item.ResolvedBalanceAfterNanousd
	return toDomainUsageLedger(item.UsageLedger)
}

type usageStatisticsMetricRow struct {
	RecordCount      int64 `gorm:"column:record_count"`
	InputTokens      int64 `gorm:"column:input_tokens"`
	CacheReadTokens  int64 `gorm:"column:cache_read_tokens"`
	CacheWriteTokens int64 `gorm:"column:cache_write_tokens"`
	OutputTokens     int64 `gorm:"column:output_tokens"`
	ReasoningTokens  int64 `gorm:"column:reasoning_tokens"`
	TotalTokens      int64 `gorm:"column:total_tokens"`
	CallCount        int64 `gorm:"column:call_count"`
	AvgLatencyMS     int64 `gorm:"column:avg_latency_ms"`
	BilledNanousd    int64 `gorm:"column:billed_nanousd"`
}

type usageStatisticsTrendRow struct {
	PeriodKey string                   `gorm:"column:period_key"`
	Metrics   usageStatisticsMetricRow `gorm:"embedded"`
}

type usageStatisticsModelRow struct {
	PlatformModelName string                   `gorm:"column:platform_model_name"`
	Metrics           usageStatisticsMetricRow `gorm:"embedded"`
}

type usageStatisticsModelTrendRow struct {
	PeriodKey         string                   `gorm:"column:period_key"`
	PlatformModelName string                   `gorm:"column:platform_model_name"`
	Metrics           usageStatisticsMetricRow `gorm:"embedded"`
}

type usageStatisticsUserRow struct {
	UserID  uint                     `gorm:"column:user_id"`
	Metrics usageStatisticsMetricRow `gorm:"embedded"`
}

type usageStatisticsUserTrendRow struct {
	PeriodKey string                   `gorm:"column:period_key"`
	UserID    uint                     `gorm:"column:user_id"`
	Metrics   usageStatisticsMetricRow `gorm:"embedded"`
}

const usageStatisticsMetricsSelect = `
	COUNT(*) AS record_count,
	COALESCE(SUM(input_tokens), 0) AS input_tokens,
	COALESCE(SUM(cache_read_tokens), 0) AS cache_read_tokens,
	COALESCE(SUM(cache_write_tokens), 0) AS cache_write_tokens,
	COALESCE(SUM(output_tokens), 0) AS output_tokens,
	COALESCE(SUM(reasoning_tokens), 0) AS reasoning_tokens,
	COALESCE(SUM(input_tokens + cache_read_tokens + cache_write_tokens + output_tokens + reasoning_tokens), 0) AS total_tokens,
	COALESCE(SUM(call_count), 0) AS call_count,
	COALESCE(ROUND(AVG(NULLIF(latency_ms, 0))), 0) AS avg_latency_ms,
	COALESCE(SUM(billed_nanousd), 0) AS billed_nanousd`

func usageStatisticsMetricsFromRow(row usageStatisticsMetricRow) domainbilling.UsageStatisticsMetrics {
	return domainbilling.UsageStatisticsMetrics{
		RecordCount:      row.RecordCount,
		InputTokens:      row.InputTokens,
		CacheReadTokens:  row.CacheReadTokens,
		CacheWriteTokens: row.CacheWriteTokens,
		OutputTokens:     row.OutputTokens,
		ReasoningTokens:  row.ReasoningTokens,
		CallCount:        row.CallCount,
		AvgLatencyMS:     row.AvgLatencyMS,
		BilledNanousd:    row.BilledNanousd,
	}
}

func (r *Repo) usageStatisticsQuery(ctx context.Context, filter repository.UsageStatisticsFilter) *gorm.DB {
	query := r.db.WithContext(ctx).
		Model(&models.UsageLedger{}).
		Where("usage_date >= ? AND usage_date < ?", filter.StartDate, filter.EndDateExclusive)
	if filter.UserID > 0 {
		query = query.Where("user_id = ?", filter.UserID)
	}
	if platformModelName := strings.TrimSpace(filter.PlatformModelName); platformModelName != "" {
		query = query.Where("platform_model_name = ?", platformModelName)
	}
	switch strings.TrimSpace(filter.BillingScope) {
	case "free":
		query = query.Where("is_free_model = ?", true)
	case "billable":
		query = query.Where("is_free_model = ?", false)
	}
	return query
}

func usageStatisticsRankOrder(rankBy string, finalTieBreaker string) string {
	primary := "billed_nanousd DESC"
	switch strings.TrimSpace(rankBy) {
	case "tokens":
		primary = "total_tokens DESC"
	case "calls":
		primary = "call_count DESC"
	}
	return primary + ", total_tokens DESC, billed_nanousd DESC, " + finalTieBreaker
}

// GetUsageStatistics 查询管理员仪表盘使用的全局用量聚合。
func (r *Repo) GetUsageStatistics(ctx context.Context, filter repository.UsageStatisticsFilter) (domainbilling.UsageStatistics, error) {
	result := domainbilling.UsageStatistics{
		Granularity: filter.Granularity,
		Trend:       []domainbilling.UsageStatisticsTrendPoint{},
		TopModels:   []domainbilling.UsageStatisticsModelRank{},
		TopUsers:    []domainbilling.UsageStatisticsUserRank{},
	}
	section := strings.TrimSpace(filter.Section)
	includeOverview := section == "" || section == "all"
	includeModels := includeOverview || section == "models"
	includeUsers := includeOverview || section == "users"
	periodExpression := r.usageDayKeyExpression()
	if filter.Granularity == "week" {
		periodExpression = r.usageWeekKeyExpression()
	} else if filter.Granularity == "month" {
		periodExpression = r.usageMonthKeyExpression()
	}

	if includeOverview {
		var totals usageStatisticsMetricRow
		if err := r.usageStatisticsQuery(ctx, filter).
			Select(usageStatisticsMetricsSelect).
			Scan(&totals).Error; err != nil {
			return result, dberror.Translate(err)
		}
		result.Totals = usageStatisticsMetricsFromRow(totals)

		trendRows := make([]usageStatisticsTrendRow, 0)
		if err := r.usageStatisticsQuery(ctx, filter).
			Select(periodExpression + " AS period_key," + usageStatisticsMetricsSelect).
			Group(periodExpression).
			Order("period_key ASC").
			Scan(&trendRows).Error; err != nil {
			return result, dberror.Translate(err)
		}
		for _, row := range trendRows {
			periodStart, err := time.Parse("2006-01-02", row.PeriodKey)
			if err != nil {
				return result, err
			}
			result.Trend = append(result.Trend, domainbilling.UsageStatisticsTrendPoint{
				PeriodStart: periodStart,
				Metrics:     usageStatisticsMetricsFromRow(row.Metrics),
			})
		}
	}

	rankLimit := filter.RankLimit
	if rankLimit <= 0 || rankLimit > 50 {
		rankLimit = 10
	}
	if includeModels {
		modelRows := make([]usageStatisticsModelRow, 0, rankLimit)
		if err := r.usageStatisticsQuery(ctx, filter).
			Select("platform_model_name," + usageStatisticsMetricsSelect).
			Group("platform_model_name").
			Order(usageStatisticsRankOrder(filter.ModelRankBy, "platform_model_name ASC")).
			Limit(rankLimit).
			Scan(&modelRows).Error; err != nil {
			return result, dberror.Translate(err)
		}
		for _, row := range modelRows {
			result.TopModels = append(result.TopModels, domainbilling.UsageStatisticsModelRank{
				PlatformModelName: row.PlatformModelName,
				Metrics:           usageStatisticsMetricsFromRow(row.Metrics),
				Trend:             []domainbilling.UsageStatisticsTrendPoint{},
			})
		}
		if len(result.TopModels) > 0 {
			modelNames := make([]string, 0, len(result.TopModels))
			modelIndexes := make(map[string]int, len(result.TopModels))
			for index, item := range result.TopModels {
				modelNames = append(modelNames, item.PlatformModelName)
				modelIndexes[item.PlatformModelName] = index
			}
			modelTrendRows := make([]usageStatisticsModelTrendRow, 0)
			if err := r.usageStatisticsQuery(ctx, filter).
				Where("platform_model_name IN ?", modelNames).
				Select(periodExpression + " AS period_key, platform_model_name," + usageStatisticsMetricsSelect).
				Group(periodExpression + ", platform_model_name").
				Order("period_key ASC, platform_model_name ASC").
				Scan(&modelTrendRows).Error; err != nil {
				return result, dberror.Translate(err)
			}
			for _, row := range modelTrendRows {
				periodStart, err := time.Parse("2006-01-02", row.PeriodKey)
				if err != nil {
					return result, err
				}
				index, exists := modelIndexes[row.PlatformModelName]
				if !exists {
					continue
				}
				result.TopModels[index].Trend = append(result.TopModels[index].Trend, domainbilling.UsageStatisticsTrendPoint{
					PeriodStart: periodStart,
					Metrics:     usageStatisticsMetricsFromRow(row.Metrics),
				})
			}
		}
	}

	if includeUsers {
		userRows := make([]usageStatisticsUserRow, 0, rankLimit)
		if err := r.usageStatisticsQuery(ctx, filter).
			Select("user_id," + usageStatisticsMetricsSelect).
			Group("user_id").
			Order(usageStatisticsRankOrder(filter.UserRankBy, "user_id ASC")).
			Limit(rankLimit).
			Scan(&userRows).Error; err != nil {
			return result, dberror.Translate(err)
		}
		for _, row := range userRows {
			result.TopUsers = append(result.TopUsers, domainbilling.UsageStatisticsUserRank{
				UserID:  row.UserID,
				Metrics: usageStatisticsMetricsFromRow(row.Metrics),
				Trend:   []domainbilling.UsageStatisticsTrendPoint{},
			})
		}
		if len(result.TopUsers) > 0 {
			userIDs := make([]uint, 0, len(result.TopUsers))
			userIndexes := make(map[uint]int, len(result.TopUsers))
			for index, item := range result.TopUsers {
				userIDs = append(userIDs, item.UserID)
				userIndexes[item.UserID] = index
			}
			userTrendRows := make([]usageStatisticsUserTrendRow, 0)
			if err := r.usageStatisticsQuery(ctx, filter).
				Where("user_id IN ?", userIDs).
				Select(periodExpression + " AS period_key, user_id," + usageStatisticsMetricsSelect).
				Group(periodExpression + ", user_id").
				Order("period_key ASC, user_id ASC").
				Scan(&userTrendRows).Error; err != nil {
				return result, dberror.Translate(err)
			}
			for _, row := range userTrendRows {
				periodStart, err := time.Parse("2006-01-02", row.PeriodKey)
				if err != nil {
					return result, err
				}
				index, exists := userIndexes[row.UserID]
				if !exists {
					continue
				}
				result.TopUsers[index].Trend = append(result.TopUsers[index].Trend, domainbilling.UsageStatisticsTrendPoint{
					PeriodStart: periodStart,
					Metrics:     usageStatisticsMetricsFromRow(row.Metrics),
				})
			}
		}
	}

	return result, nil
}

// ListMonthlyUsageByUser 按月份聚合用户用量。
func (r *Repo) ListMonthlyUsageByUser(ctx context.Context, userID uint, limit int) ([]domainbilling.UsageMonthlySummary, error) {
	if limit <= 0 {
		limit = 6
	}
	if limit > 24 {
		limit = 24
	}
	now := time.Now()
	endMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, 1, 0)

	type monthlyUsageRow struct {
		MonthKey         string `gorm:"column:month_key"`
		RecordCount      int64  `gorm:"column:record_count"`
		InputTokens      int64  `gorm:"column:input_tokens"`
		CacheReadTokens  int64  `gorm:"column:cache_read_tokens"`
		CacheWriteTokens int64  `gorm:"column:cache_write_tokens"`
		OutputTokens     int64  `gorm:"column:output_tokens"`
		ReasoningTokens  int64  `gorm:"column:reasoning_tokens"`
		CallCount        int64  `gorm:"column:call_count"`
		DurationSeconds  int64  `gorm:"column:duration_seconds"`
		AvgLatencyMS     int64  `gorm:"column:avg_latency_ms"`
		BilledNanousd    int64  `gorm:"column:billed_nanousd"`
	}

	rows := make([]monthlyUsageRow, 0)
	monthKeyExpression := r.usageMonthKeyExpression()
	if err := r.db.WithContext(ctx).
		Model(&models.UsageLedger{}).
		Select(monthKeyExpression+` AS month_key,
			COUNT(*) AS record_count,
			COALESCE(SUM(input_tokens), 0) AS input_tokens,
			COALESCE(SUM(cache_read_tokens), 0) AS cache_read_tokens,
			COALESCE(SUM(cache_write_tokens), 0) AS cache_write_tokens,
			COALESCE(SUM(output_tokens), 0) AS output_tokens,
			COALESCE(SUM(reasoning_tokens), 0) AS reasoning_tokens,
			COALESCE(SUM(call_count), 0) AS call_count,
			COALESCE(SUM(duration_seconds), 0) AS duration_seconds,
			COALESCE(ROUND(AVG(NULLIF(latency_ms, 0))), 0) AS avg_latency_ms,
			COALESCE(SUM(billed_nanousd), 0) AS billed_nanousd
			`).
		Where("user_id = ? AND usage_date < ?", userID, endMonth).
		Group(monthKeyExpression).
		Order("month_key DESC").
		Limit(limit).
		Scan(&rows).Error; err != nil {
		return nil, dberror.Translate(err)
	}

	results := make([]domainbilling.UsageMonthlySummary, 0, len(rows))
	for _, row := range rows {
		monthStartAt, err := time.Parse("2006-01-02", row.MonthKey)
		if err != nil {
			return nil, err
		}
		results = append(results, domainbilling.UsageMonthlySummary{
			MonthStartAt:     monthStartAt,
			RecordCount:      row.RecordCount,
			InputTokens:      row.InputTokens,
			CacheReadTokens:  row.CacheReadTokens,
			CacheWriteTokens: row.CacheWriteTokens,
			OutputTokens:     row.OutputTokens,
			ReasoningTokens:  row.ReasoningTokens,
			CallCount:        row.CallCount,
			DurationSeconds:  row.DurationSeconds,
			AvgLatencyMS:     row.AvgLatencyMS,
			BilledNanousd:    row.BilledNanousd,
		})
	}
	return results, nil
}

// GetUserCreatedAt 查询用户注册时间。
func (r *Repo) GetUserCreatedAt(ctx context.Context, userID uint) (time.Time, error) {
	var item models.User
	if err := r.db.WithContext(ctx).
		Select("created_at").
		Where("id = ?", userID).
		First(&item).Error; err != nil {
		return time.Time{}, dberror.Translate(err)
	}
	return item.CreatedAt, nil
}

// GetDailyActivityByUser 基于不可变用量流水聚合用户主动发起的模型请求。
// 现有 (user_id, usage_date) 索引先限定用户与日期范围，再判断内部调用；
// 查询成本随单个用户窗口内的实际用量增长，不扫描全局消息表。
func (r *Repo) GetDailyActivityByUser(ctx context.Context, userID uint, startDate time.Time, endDate time.Time) ([]domainuser.DailyActivity, error) {
	type dailyActivityRow struct {
		UsageDate    time.Time `gorm:"column:usage_date"`
		RequestCount int64     `gorm:"column:request_count"`
		TokenUsage   int64     `gorm:"column:token_usage"`
	}

	rows := make([]dailyActivityRow, 0)
	if err := r.db.WithContext(ctx).
		Model(&models.UsageLedger{}).
		Select(`usage_date,
			COUNT(*) AS request_count,
			COALESCE(SUM(input_tokens + cache_read_tokens + cache_write_tokens + output_tokens + reasoning_tokens), 0) AS token_usage`).
		Where("user_id = ? AND usage_date >= ? AND usage_date < ?", userID, startDate, endDate).
		Where("NOT (" + r.serviceOnlyUsageExpression() + ")").
		Group("usage_date").
		Order("usage_date ASC").
		Scan(&rows).Error; err != nil {
		return nil, dberror.Translate(err)
	}

	results := make([]domainuser.DailyActivity, 0, len(rows))
	for _, row := range rows {
		results = append(results, domainuser.DailyActivity{
			Date:         row.UsageDate.Format("2006-01-02"),
			RequestCount: row.RequestCount,
			TokenUsage:   row.TokenUsage,
		})
	}
	return results, nil
}

// ListDailyUsageByUser 按日期聚合用户用量。
func (r *Repo) ListDailyUsageByUser(ctx context.Context, userID uint, startDate time.Time, endDate time.Time) ([]domainbilling.UsageDailySummary, error) {
	type dailyModelUsageRow struct {
		UsageDateKey      string `gorm:"column:usage_date_key"`
		PlatformModelName string `gorm:"column:platform_model_name"`
		RecordCount       int64  `gorm:"column:record_count"`
		InputTokens       int64  `gorm:"column:input_tokens"`
		CacheReadTokens   int64  `gorm:"column:cache_read_tokens"`
		CacheWriteTokens  int64  `gorm:"column:cache_write_tokens"`
		OutputTokens      int64  `gorm:"column:output_tokens"`
		ReasoningTokens   int64  `gorm:"column:reasoning_tokens"`
		CallCount         int64  `gorm:"column:call_count"`
		DurationSeconds   int64  `gorm:"column:duration_seconds"`
		AvgLatencyMS      int64  `gorm:"column:avg_latency_ms"`
		LatencyCount      int64  `gorm:"column:latency_count"`
		BilledNanousd     int64  `gorm:"column:billed_nanousd"`
	}

	modelRows := make([]dailyModelUsageRow, 0)
	dayKeyExpression := r.usageDayKeyExpression()
	if err := r.db.WithContext(ctx).
		Model(&models.UsageLedger{}).
		Select(dayKeyExpression+` AS usage_date_key,
			platform_model_name,
			COUNT(*) AS record_count,
			COALESCE(SUM(input_tokens), 0) AS input_tokens,
			COALESCE(SUM(cache_read_tokens), 0) AS cache_read_tokens,
			COALESCE(SUM(cache_write_tokens), 0) AS cache_write_tokens,
			COALESCE(SUM(output_tokens), 0) AS output_tokens,
			COALESCE(SUM(reasoning_tokens), 0) AS reasoning_tokens,
			COALESCE(SUM(call_count), 0) AS call_count,
			COALESCE(SUM(duration_seconds), 0) AS duration_seconds,
			COALESCE(ROUND(AVG(NULLIF(latency_ms, 0))), 0) AS avg_latency_ms,
			COUNT(NULLIF(latency_ms, 0)) AS latency_count,
			COALESCE(SUM(billed_nanousd), 0) AS billed_nanousd
		`).
		Where("user_id = ? AND usage_date >= ? AND usage_date < ?", userID, startDate, endDate).
		Group(dayKeyExpression + ", platform_model_name").
		Order("usage_date_key ASC, billed_nanousd DESC, platform_model_name ASC").
		Scan(&modelRows).Error; err != nil {
		return nil, dberror.Translate(err)
	}

	resultsByDate := make(map[string]domainbilling.UsageDailySummary)
	dateKeys := make([]string, 0)
	latencyCountsByDate := make(map[string]int64)
	modelsByDate := make(map[string][]domainbilling.UsageDailyModelSummary)
	for _, row := range modelRows {
		key := row.UsageDateKey
		usageDate, err := time.Parse("2006-01-02", key)
		if err != nil {
			return nil, err
		}
		summary, exists := resultsByDate[key]
		if !exists {
			summary = domainbilling.UsageDailySummary{UsageDate: usageDate}
			dateKeys = append(dateKeys, key)
		}
		summary.RecordCount += row.RecordCount
		summary.InputTokens += row.InputTokens
		summary.CacheReadTokens += row.CacheReadTokens
		summary.CacheWriteTokens += row.CacheWriteTokens
		summary.OutputTokens += row.OutputTokens
		summary.ReasoningTokens += row.ReasoningTokens
		summary.CallCount += row.CallCount
		summary.DurationSeconds += row.DurationSeconds
		summary.BilledNanousd += row.BilledNanousd
		if row.LatencyCount > 0 {
			currentLatencyCount := latencyCountsByDate[key]
			summary.AvgLatencyMS = weightedAverageLatency(summary.AvgLatencyMS, currentLatencyCount, row.AvgLatencyMS, row.LatencyCount)
			latencyCountsByDate[key] = currentLatencyCount + row.LatencyCount
		}
		resultsByDate[key] = summary
		modelsByDate[key] = append(modelsByDate[key], domainbilling.UsageDailyModelSummary{
			PlatformModelName: row.PlatformModelName,
			RecordCount:       row.RecordCount,
			InputTokens:       row.InputTokens,
			CacheReadTokens:   row.CacheReadTokens,
			CacheWriteTokens:  row.CacheWriteTokens,
			OutputTokens:      row.OutputTokens,
			ReasoningTokens:   row.ReasoningTokens,
			CallCount:         row.CallCount,
			DurationSeconds:   row.DurationSeconds,
			AvgLatencyMS:      row.AvgLatencyMS,
			BilledNanousd:     row.BilledNanousd,
		})
	}

	results := make([]domainbilling.UsageDailySummary, 0, len(dateKeys))
	for _, key := range dateKeys {
		summary := resultsByDate[key]
		summary.Models = modelsByDate[key]
		results = append(results, summary)
	}
	return results, nil
}

func weightedAverageLatency(currentAvg int64, currentCount int64, nextAvg int64, nextCount int64) int64 {
	totalCount := currentCount + nextCount
	if totalCount <= 0 {
		return 0
	}
	return ((currentAvg * currentCount) + (nextAvg * nextCount)) / totalCount
}

// SumTotalBilledNanousd 统计用户不限时间的累计计费金额(仅付费模型流水,不含充值与兑换入账)。
func (r *Repo) SumTotalBilledNanousd(ctx context.Context, userID uint) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).
		Model(&models.UsageLedger{}).
		Select("COALESCE(SUM(billed_nanousd), 0)").
		Where("user_id = ? AND is_free_model = ?", userID, false).
		Scan(&total).Error
	if err != nil {
		return 0, dberror.Translate(err)
	}
	return total, nil
}

func toDomainModelPricing(item models.ModelPricing) domainbilling.ModelPricing {
	return domainbilling.ModelPricing{
		ID:                          item.ID,
		PlatformModelName:           item.PlatformModelName,
		Currency:                    item.Currency,
		IsFree:                      item.IsFree,
		PricingMode:                 domainbilling.NormalizePricingMode(item.PricingMode),
		InputNanousdPerMTokens:      item.InputNanousdPerMTokens,
		CacheReadNanousdPerMTokens:  item.CacheReadNanousdPerMTokens,
		CacheWriteNanousdPerMTokens: item.CacheWriteNanousdPerMTokens,
		CacheWritePriceBasis:        item.CacheWritePriceBasis,
		OutputNanousdPerMTokens:     item.OutputNanousdPerMTokens,
		CallNanousdPerCall:          item.CallNanousdPerCall,
		DurationNanousdPerSecond:    item.DurationNanousdPerSecond,
		TieredPricingJSON:           item.TieredPricingJSON,
		SchedulePricingJSON:         item.SchedulePricingJSON,
		CreatedAt:                   item.CreatedAt,
		UpdatedAt:                   item.UpdatedAt,
	}
}

// emptyJSONObject 把空字符串落库为 {}，与列默认值一致。
func emptyJSONObject(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "{}"
	}
	return raw
}

func toModelUsageLedger(usage *domainbilling.UsageLedger) models.UsageLedger {
	return models.UsageLedger{
		UserID:              usage.UserID,
		RefNo:               strings.TrimSpace(usage.RefNo),
		ConversationID:      usage.ConversationID,
		ProviderProtocol:    usage.ProviderProtocol,
		UpstreamName:        usage.UpstreamName,
		PlatformModelName:   usage.PlatformModelName,
		RoutedBindingCode:   usage.RoutedBindingCode,
		UpstreamModelName:   usage.UpstreamModelName,
		IsFreeModel:         usage.IsFreeModel,
		BillingAt:           usage.BillingAt,
		UsageDate:           usage.UsageDate,
		InputTokens:         usage.InputTokens,
		CacheReadTokens:     usage.CacheReadTokens,
		CacheWriteTokens:    usage.CacheWriteTokens,
		CacheWrite5mTokens:  usage.CacheWrite5mTokens,
		CacheWrite1hTokens:  usage.CacheWrite1hTokens,
		OutputTokens:        usage.OutputTokens,
		ReasoningTokens:     usage.ReasoningTokens,
		CallCount:           usage.CallCount,
		DurationSeconds:     usage.DurationSeconds,
		LatencyMS:           usage.LatencyMS,
		UsageSpeed:          usage.UsageSpeed,
		ServiceTier:         usage.ServiceTier,
		BilledCurrency:      usage.BilledCurrency,
		BilledNanousd:       usage.BilledNanousd,
		BalanceAfterNanousd: usage.BalanceAfterNanousd,
		PricingSnapshotJSON: usage.PricingSnapshotJSON,
	}
}

func toDomainUsageLedger(item models.UsageLedger) domainbilling.UsageLedger {
	return domainbilling.UsageLedger{
		ID:                  item.ID,
		UserID:              item.UserID,
		RefNo:               item.RefNo,
		ConversationID:      item.ConversationID,
		ProviderProtocol:    item.ProviderProtocol,
		UpstreamName:        item.UpstreamName,
		PlatformModelName:   item.PlatformModelName,
		RoutedBindingCode:   item.RoutedBindingCode,
		UpstreamModelName:   item.UpstreamModelName,
		IsFreeModel:         item.IsFreeModel,
		BillingAt:           item.BillingAt,
		UsageDate:           item.UsageDate,
		InputTokens:         item.InputTokens,
		CacheReadTokens:     item.CacheReadTokens,
		CacheWriteTokens:    item.CacheWriteTokens,
		CacheWrite5mTokens:  item.CacheWrite5mTokens,
		CacheWrite1hTokens:  item.CacheWrite1hTokens,
		OutputTokens:        item.OutputTokens,
		ReasoningTokens:     item.ReasoningTokens,
		CallCount:           item.CallCount,
		DurationSeconds:     item.DurationSeconds,
		LatencyMS:           item.LatencyMS,
		UsageSpeed:          item.UsageSpeed,
		ServiceTier:         item.ServiceTier,
		BilledCurrency:      item.BilledCurrency,
		BilledNanousd:       item.BilledNanousd,
		BalanceAfterNanousd: item.BalanceAfterNanousd,
		PricingSnapshotJSON: item.PricingSnapshotJSON,
		CreatedAt:           item.CreatedAt,
		UpdatedAt:           item.UpdatedAt,
	}
}

func getOrCreateBillingAccountForUpdate(tx *gorm.DB, userID uint) (*models.BillingAccount, error) {
	if userID == 0 {
		return nil, repository.ErrInvalidInput
	}
	var account models.BillingAccount
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", userID).First(&account).Error
	if err == nil {
		return &account, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, dberror.Translate(err)
	}
	account = models.BillingAccount{
		UserID:         userID,
		Currency:       "USD",
		BalanceNanousd: 0,
		Status:         "active",
	}
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoNothing: true,
	}).Create(&account).Error; err != nil {
		return nil, dberror.Translate(err)
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ?", userID).First(&account).Error; err != nil {
		return nil, dberror.Translate(err)
	}
	return &account, nil
}

func toDomainBillingAccount(item models.BillingAccount) domainbilling.BillingAccount {
	return domainbilling.BillingAccount{
		ID:             item.ID,
		UserID:         item.UserID,
		Currency:       item.Currency,
		BalanceNanousd: item.BalanceNanousd,
		Status:         item.Status,
		CreatedAt:      item.CreatedAt,
		UpdatedAt:      item.UpdatedAt,
	}
}

func normalizeCurrency(value string) string {
	normalized := strings.ToUpper(strings.TrimSpace(value))
	if normalized == "" {
		return "USD"
	}
	return normalized
}

func clampNonNegative(value int64) int64 {
	if value < 0 {
		return 0
	}
	return value
}
