package channel

import (
	"context"
	"sync"
	"time"

	appbilling "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/billing"
	appstorage "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/objectstorage"
	domainchannel "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/channel"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/llm"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"
)

type billingModelPricingFilter interface {
	GetBillingMode(ctx context.Context) (string, error)
	ListPublicModelPricing(ctx context.Context) (map[string]appbilling.PublicModelPricing, error)
}

// llmGateway 定义渠道探活与模型目录同步所需的上游调用能力。
type llmGateway interface {
	Generate(ctx context.Context, route llm.RouteConfig, input llm.GenerateInput) (*llm.GenerateOutput, error)
	ListModels(ctx context.Context, route llm.RouteConfig) ([]llm.ModelItem, error)
}

// Service 封装上游、平台模型与路由绑定业务能力。
type Service struct {
	cfg                 *config.Runtime
	repo                repository.ChannelRepository
	presentationRepo    repository.ModelPresentationRepository
	iconAssetRepo       repository.ModelIconAssetRepository
	cache               repository.ChannelCacheRepository
	llmClient           llmGateway
	modelPricingFilter  billingModelPricingFilter
	logger              *zap.Logger
	objectStoreProvider appstorage.Provider
	localAPIKeyCounters sync.Map

	modelCatalogMu         sync.RWMutex
	modelCatalog           []ModelView
	modelCatalogMode       string
	modelCatalogValidUntil time.Time
	modelCatalogGeneration uint64
	modelCatalogRequests   singleflight.Group

	// modelsDevCatalog 是 models.dev 模型目录（推理能力与输入模态），与上面的平台模型列表缓存无关。
	modelsDevCatalog modelCatalogStore

	breakerDefaultsMu         sync.RWMutex
	breakerDefaults           domainchannel.BreakerDefaults
	breakerDefaultsLoaded     bool
	breakerDefaultsValidUntil time.Time
}

// SetObjectStoreProvider 注入运行时对象存储，用于管理员自定义模型图标。
func (s *Service) SetObjectStoreProvider(provider appstorage.Provider) {
	s.objectStoreProvider = provider
}

// SetModelIconAssetRepository 注入自定义模型图标元数据仓储。
func (s *Service) SetModelIconAssetRepository(repo repository.ModelIconAssetRepository) {
	s.iconAssetRepo = repo
}

func (s *Service) llmAttribution() (string, string) {
	if s == nil || s.cfg == nil {
		return "", ""
	}
	cfg := s.cfg.Snapshot()
	return cfg.PublicWebBaseURL, cfg.AppName
}

// ResolvedRoute 模型请求路由结果。
type ResolvedRoute struct {
	RouteID                         uint
	PlatformModelID                 uint
	PlatformModelName               string
	UpstreamModelID                 uint
	UpstreamID                      uint
	UpstreamName                    string
	BindingCode                     string
	Protocol                        string
	BaseURL                         string
	APIKey                          string
	ConnectTimeoutMS                int
	ReadTimeoutMS                   int
	StreamIdleTimeoutMS             int
	HeadersJSON                     string
	ModelVendor                     string
	ModelIcon                       string
	ModelCapabilitiesJSON           string
	ModelSystemPrompt               string
	UpstreamModel                   string
	ReasoningContentPassback        bool
	ReasoningPassbackRequestOptions map[string]any
	// CatalogReasoning 为 models.dev 目录在该路由协议上推导出的推理能力，仅在模型未显式声明时填充；
	// 与显式声明、旧配置推断的优先级由请求链路统一裁决。
	CatalogReasoning *domainchannel.ReasoningCapability
	// CatalogInputModalities 为 models.dev 目录中该模型声明的输入模态；只在模型未显式声明 inputModalities 时生效。
	CatalogInputModalities          []string
	UpstreamCbFailureThreshold      int
	UpstreamCbModelThreshold        int
	UpstreamCbThresholdLogic        string
	UpstreamCbDurationMin           int
	UpstreamCbWindowMin             int
	PlatformModelCbPolicyMode       string
	PlatformModelCbFailureThreshold int
	PlatformModelCbDurationMin      int
	PlatformModelCbWindowMin        int
	ModelCbFailureThreshold         int
	ModelCbDurationMin              int
	ModelCbWindowMin                int
	UpstreamProbeGranted            bool
	ModelProbeGranted               bool
	// UntrustedEndpoint 为 true 表示端点由普通用户配置（自带 Key）：调用方必须把它原样传入
	// llm.RouteConfig，使请求只走强制 SSRF 防护、不跟随重定向的客户端。
	UntrustedEndpoint bool
}

// ResolveRouteInput 路由解析输入。
type ResolveRouteInput struct {
	PlatformModelName string
	TaskType          string
	Scope             string
	UserID            uint
	ConversationID    uint
	RequestID         string
	ExcludedRouteIDs  []uint
}

type routeCandidate struct {
	row    repository.ChannelUpstreamRouteRow
	apiKey string
}

type routeFailureClass string

const (
	routeFailureCircuit          routeFailureClass = "circuit"
	routeFailureRateLimit        routeFailureClass = "rate_limit"
	routeFailureIgnore           routeFailureClass = "ignore"
	circuitProbeTTLSec                             = 30
	modelCatalogCacheTTL                           = 30 * time.Second
	breakerDefaultsCacheTTL                        = 5 * time.Second
	breakerDefaultsErrorRetryTTL                   = time.Second
)

const (
	ModelAccessScopePublic   = "public"
	ModelAccessScopeInternal = "internal"

	RouteScopeUser     = "user"
	RouteScopeInternal = "internal"
)

// NewServiceWithRuntime 创建使用运行时配置容器的服务。
func NewServiceWithRuntime(cfg *config.Runtime, repo repository.ChannelRepository, presentationRepo repository.ModelPresentationRepository, cache repository.ChannelCacheRepository, llmClient llmGateway) *Service {
	return &Service{
		cfg:              cfg,
		repo:             repo,
		presentationRepo: presentationRepo,
		cache:            cache,
		llmClient:        llmClient,
	}
}

// SetBillingModelPricingFilter 注入计费模型过滤器，用于用户侧模型选择列表。
func (s *Service) SetBillingModelPricingFilter(filter billingModelPricingFilter) {
	s.modelPricingFilter = filter
}

// SetLogger 注入结构化日志记录器。
func (s *Service) SetLogger(logger *zap.Logger) {
	s.logger = logger
}

func (s *Service) debug(message string, fields ...zap.Field) {
	if s.logger == nil {
		return
	}
	s.logger.Debug(message, fields...)
}

func (s *Service) warn(message string, fields ...zap.Field) {
	if s.logger == nil {
		return
	}
	s.logger.Warn(message, fields...)
}

// InvalidateModelCatalog 清除用户侧模型目录缓存。
func (s *Service) InvalidateModelCatalog() {
	if s == nil {
		return
	}
	s.modelCatalogMu.Lock()
	s.modelCatalog = nil
	s.modelCatalogMode = ""
	s.modelCatalogValidUntil = time.Time{}
	s.modelCatalogGeneration++
	s.modelCatalogMu.Unlock()
}
