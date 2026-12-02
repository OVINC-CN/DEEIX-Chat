package models

import "time"

// BillingAccount 记录用户按量计费余额账户。
type BillingAccount struct {
	BaseModel
	UserID         uint   `gorm:"not null;uniqueIndex:idx_billing_accounts_user_id;comment:用户ID"`
	Currency       string `gorm:"size:16;not null;default:'USD';comment:余额币种"`
	BalanceNanousd int64  `gorm:"not null;default:0;comment:余额(纳美元)"`
	Status         string `gorm:"size:32;not null;default:'active';index:idx_billing_accounts_status;comment:账户状态"`
}

// TableName 指定表名。
func (BillingAccount) TableName() string {
	return "billing_accounts"
}

// BalanceTransaction 记录余额变动流水。
type BalanceTransaction struct {
	BaseModel
	AccountID           uint   `gorm:"not null;index:idx_billing_balance_transactions_account_id;comment:余额账户ID"`
	UserID              uint   `gorm:"not null;index:idx_billing_balance_transactions_user_id;comment:用户ID"`
	Type                string `gorm:"size:32;not null;index:idx_billing_balance_transactions_type;comment:流水类型"`
	AmountNanousd       int64  `gorm:"not null;default:0;comment:变动金额(纳美元)"`
	BalanceAfterNanousd int64  `gorm:"not null;default:0;comment:变动后余额(纳美元)"`
	RefType             string `gorm:"size:64;not null;default:'';index:idx_billing_balance_transactions_ref;comment:关联对象类型"`
	RefID               uint   `gorm:"not null;default:0;index:idx_billing_balance_transactions_ref;comment:关联对象ID"`
	RefNo               string `gorm:"size:128;not null;default:'';index:idx_billing_balance_transactions_ref_no;comment:关联对象编号"`
	Description         string `gorm:"size:255;not null;default:'';comment:流水说明"`
}

// TableName 指定表名。
func (BalanceTransaction) TableName() string {
	return "billing_balance_transactions"
}

// UsageReservation 记录模型调用在结算前占用的余额与周期额度预算。
type UsageReservation struct {
	BaseModel
	UserID           uint       `gorm:"not null;uniqueIndex:idx_billing_usage_reservations_user_ref,priority:1;index:idx_billing_usage_reservations_user_status;comment:用户ID"`
	RefNo            string     `gorm:"size:128;not null;uniqueIndex:idx_billing_usage_reservations_user_ref,priority:2;comment:调用幂等编号"`
	Mode             string     `gorm:"size:16;not null;index:idx_billing_usage_reservations_mode;comment:计费模式"`
	BalanceNanousd   int64      `gorm:"not null;default:0;comment:预留余额预算(纳美元)"`
	Status           string     `gorm:"size:24;not null;index:idx_billing_usage_reservations_user_status;comment:状态(active/settled/released/reconciliation)"`
	UsageLedgerID    uint       `gorm:"not null;default:0;index:idx_billing_usage_reservations_ledger_id;comment:结算用量账本ID"`
	ExpiresAt        time.Time  `gorm:"not null;index:idx_billing_usage_reservations_expires_at;comment:预算占用过期时间"`
	SettledAt        *time.Time `gorm:"comment:结算时间"`
	ReleasedAt       *time.Time `gorm:"comment:释放时间"`
	ReconciliationAt *time.Time `gorm:"comment:进入待核对状态时间"`
	FailureCode      string     `gorm:"size:64;not null;default:'';comment:待核对原因代码"`
}

// TableName 指定表名。
func (UsageReservation) TableName() string {
	return "billing_usage_reservations"
}

// ModelPricing 定义平台模型名对应的统一计费单价。
type ModelPricing struct {
	BaseModel
	PlatformModelName           string `gorm:"size:128;not null;uniqueIndex:idx_billing_model_prices_name;comment:平台模型名计费key"`
	Currency                    string `gorm:"size:16;not null;default:'USD';comment:计费币种"`
	IsFree                      bool   `gorm:"not null;default:false;index:idx_billing_model_prices_is_free;comment:是否免费模型"`
	PricingMode                 string `gorm:"size:16;not null;default:'token';comment:计费模式(token/call/duration/tiered)"`
	InputNanousdPerMTokens      int64  `gorm:"not null;default:0;comment:输入token单价(每百万token,纳美元)"`
	CacheReadNanousdPerMTokens  int64  `gorm:"not null;default:0;comment:缓存读取token单价(每百万token,纳美元)"`
	CacheWriteNanousdPerMTokens int64  `gorm:"not null;default:0;comment:缓存写入token单价(每百万token,纳美元)"`
	CacheWritePriceBasis        string `gorm:"size:32;not null;default:'';comment:缓存写入价格基准(空值为旧版协议倍率)"`
	OutputNanousdPerMTokens     int64  `gorm:"not null;default:0;comment:输出token单价(每百万token,纳美元)"`
	CallNanousdPerCall          int64  `gorm:"not null;default:0;comment:按次单价(每次,纳美元)"`
	DurationNanousdPerSecond    int64  `gorm:"not null;default:0;comment:按秒单价(每秒,纳美元)"`
	TieredPricingJSON           string `gorm:"type:longtext;not null;default:('{}');comment:阶梯计费配置JSON"`
	SchedulePricingJSON         string `gorm:"type:longtext;not null;default:('{}');comment:时段倍率配置JSON"`
}

// TableName 指定表名。
func (ModelPricing) TableName() string {
	return "billing_model_prices"
}

// UsageLedger 记录每日消费与Token使用量，保留计费快照用于审计追溯。
type UsageLedger struct {
	BaseModel
	UserID              uint      `gorm:"not null;index:idx_billing_usage_ledgers_user_id;index:idx_billing_usage_ledgers_user_date,priority:1;index:idx_billing_usage_ledgers_user_billing_at,priority:1;comment:用户ID"`
	RefNo               string    `gorm:"size:128;not null;default:'';comment:运行级幂等编号(与计费授权编号一致)"`
	ConversationID      uint      `gorm:"not null;index:idx_billing_usage_ledgers_conversation_id;comment:会话ID"`
	ProviderProtocol    string    `gorm:"size:64;not null;default:'';index:idx_billing_usage_ledgers_provider_protocol;comment:协议适配器快照"`
	UpstreamName        string    `gorm:"size:128;not null;default:'';comment:上游名称"`
	PlatformModelName   string    `gorm:"size:128;not null;default:'';index:idx_billing_usage_ledgers_platform_model_name;comment:平台模型名"`
	RoutedBindingCode   string    `gorm:"size:64;not null;default:'';index:idx_billing_usage_ledgers_routed_binding_code;comment:实际路由上游模型绑定编码"`
	UpstreamModelName   string    `gorm:"size:256;not null;default:'';comment:上游真实模型名"`
	IsFreeModel         bool      `gorm:"not null;default:false;index:idx_billing_usage_ledgers_is_free_model;comment:是否免费模型用量"`
	BillingAt           time.Time `gorm:"autoCreateTime;index:idx_billing_usage_ledgers_billing_at;index:idx_billing_usage_ledgers_user_billing_at,priority:2;comment:计费归属时间"`
	UsageDate           time.Time `gorm:"type:date;not null;index:idx_billing_usage_ledgers_usage_date;index:idx_billing_usage_ledgers_user_date,priority:2;comment:消费日期"`
	InputTokens         int64     `gorm:"not null;default:0;comment:输入Token"`
	CacheReadTokens     int64     `gorm:"not null;default:0;comment:缓存读取Token"`
	CacheWriteTokens    int64     `gorm:"not null;default:0;comment:缓存写入Token"`
	CacheWrite5mTokens  int64     `gorm:"column:cache_write_5m_tokens;not null;default:0;comment:5分钟缓存写入Token"`
	CacheWrite1hTokens  int64     `gorm:"column:cache_write_1h_tokens;not null;default:0;comment:1小时缓存写入Token"`
	OutputTokens        int64     `gorm:"not null;default:0;comment:输出Token"`
	ReasoningTokens     int64     `gorm:"not null;default:0;comment:推理Token"`
	CallCount           int64     `gorm:"not null;default:0;comment:调用次数"`
	DurationSeconds     int64     `gorm:"not null;default:0;comment:计费时长秒数"`
	LatencyMS           int64     `gorm:"not null;default:0;comment:调用耗时毫秒"`
	UsageSpeed          string    `gorm:"size:32;not null;default:'';comment:计费速度档位"`
	ServiceTier         string    `gorm:"size:32;not null;default:'';comment:计费服务等级"`
	BilledCurrency      string    `gorm:"size:16;not null;default:'USD';comment:计费币种"`
	BilledNanousd       int64     `gorm:"not null;default:0;comment:账单金额(纳美元)"`
	BalanceAfterNanousd *int64    `gorm:"comment:调用结算后按量余额(纳美元)"`
	PricingSnapshotJSON string    `gorm:"type:longtext;not null;default:('');comment:计费快照JSON"`
}

// TableName 指定表名。
func (UsageLedger) TableName() string {
	return "billing_usage_ledgers"
}
