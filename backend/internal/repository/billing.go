package repository

import (
	"context"
	"time"

	domainbilling "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/billing"
)

// BillingRepository 定义计费流程依赖的持久化能力。
type BillingRepository interface {
	AddUsage(ctx context.Context, usage *domainbilling.UsageLedger) error
	AddUsageAndSettleBalance(ctx context.Context, usage *domainbilling.UsageLedger, reservation *domainbilling.UsageBalanceReservation) error
	ReserveUsageBalance(ctx context.Context, input domainbilling.UsageBalanceReservationRequest) (*domainbilling.UsageBalanceReservation, error)
	// RaiseUsageBalanceReservation 把有效预留抬高到不低于 requiredNanousd；预留已足够时保持原值，
	// 可用预算不足返回 ErrInsufficientBalance。
	RaiseUsageBalanceReservation(ctx context.Context, userID uint, refNo string, requiredNanousd int64) error
	RenewUsageBalanceReservation(ctx context.Context, userID uint, refNo string) error
	ReleaseUsageBalanceReservation(ctx context.Context, userID uint, refNo string) error
	MarkUsageReservationReconciliationRequired(ctx context.Context, userID uint, refNo string, failureCode string) error
	GetOrCreateBillingAccount(ctx context.Context, userID uint) (*domainbilling.BillingAccount, error)
	ListBillingAccountsByUserIDs(ctx context.Context, userIDs []uint) ([]domainbilling.BillingAccount, error)
	SetBillingAccountBalance(ctx context.Context, userID uint, balanceNanousd int64, refNo string, description string) (*domainbilling.BillingAccount, error)
	GetBillingPrepaidAmountNanousd(ctx context.Context) (int64, error)
	GetModelPricing(ctx context.Context, platformModelName string) (*domainbilling.ModelPricing, error)
	ListModelPricing(ctx context.Context, query string, offset int, limit int) ([]domainbilling.ModelPricing, int64, error)
	UpsertModelPricing(ctx context.Context, item *domainbilling.ModelPricing) (*domainbilling.ModelPricing, error)
	ListUsageByUser(ctx context.Context, userID uint, filter UsageListFilter, offset int, limit int) ([]domainbilling.UsageLedger, int64, error)
	ListUsageLogs(ctx context.Context, filter UsageLogListFilter, offset int, limit int) ([]domainbilling.UsageLedger, int64, error)
	GetUserCreatedAt(ctx context.Context, userID uint) (time.Time, error)
	ListMonthlyUsageByUser(ctx context.Context, userID uint, limit int) ([]domainbilling.UsageMonthlySummary, error)
	ListDailyUsageByUser(ctx context.Context, userID uint, startDate time.Time, endDate time.Time) ([]domainbilling.UsageDailySummary, error)
	SumTotalBilledNanousd(ctx context.Context, userID uint) (int64, error)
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

// UsageStatisticsFilter 描述管理员用量统计的聚合范围和维度。
type UsageStatisticsFilter struct {
	StartDate         time.Time
	EndDateExclusive  time.Time
	UserID            uint
	PlatformModelName string
	BillingScope      string
	Granularity       string
	Section           string
	ModelRankBy       string
	UserRankBy        string
	RankLimit         int
}

// UsageStatisticsRepository 提供独立于计费写入仓储的管理员统计能力。
// 独立接口可避免为统计功能扩大 BillingRepository 及其测试桩。
type UsageStatisticsRepository interface {
	GetUsageStatistics(ctx context.Context, filter UsageStatisticsFilter) (domainbilling.UsageStatistics, error)
}
