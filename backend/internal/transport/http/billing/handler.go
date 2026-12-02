package billing

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	appbilling "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/billing"
	appsettings "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/settings"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/pagination"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/response"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/transport/http/middleware"
	"github.com/gin-gonic/gin"
)

// Handler 封装计费 HTTP 处理。
type Handler struct {
	service         *appbilling.Service
	settings        *appsettings.Service
	officialPricing *appbilling.OfficialPricingService
}

// NewHandler 创建处理器。
func NewHandler(
	service *appbilling.Service,
	settingsService *appsettings.Service,
	officialPricing *appbilling.OfficialPricingService,
) *Handler {
	return &Handler{
		service:         service,
		settings:        settingsService,
		officialPricing: officialPricing,
	}
}

func (h *Handler) recordAudit(c *gin.Context, userID uint, action string, resource string, resourceID string, detail any) {
	h.service.RecordAudit(c.Request.Context(), appbilling.AuditInput{
		ActorUserID: userID,
		RequestID:   middleware.MustRequestID(c),
		Action:      action,
		Resource:    resource,
		ResourceID:  resourceID,
		IP:          c.ClientIP(),
		UserAgent:   c.Request.UserAgent(),
		Detail:      detail,
	})
}

// GetBillingConfig godoc
// @Summary 管理员查询计费配置
// @Description 查询按量计费预留金额和显示币种
// @Tags admin-billing
// @Accept json
// @Produce json
// @Security BearerAuth
// @Success 200 {object} BillingConfigResponseDoc
// @Failure 500 {object} ErrorDoc
// @Router /admin/billing/config [get]
func (h *Handler) GetBillingConfig(c *gin.Context) {
	config, err := h.loadBillingConfig(c.Request.Context())
	if err != nil {
		response.InternalError(c, err)
		return
	}
	response.Success(c, BillingConfigDataResponse{Config: config})
}

func (h *Handler) loadBillingConfig(ctx context.Context) (BillingConfigResponse, error) {
	prepaidAmountUSD := 0.0
	displayCurrency := "USD"
	if h.settings != nil {
		items, err := h.settings.ListByNamespace(ctx, "billing")
		if err != nil {
			return BillingConfigResponse{}, err
		}
		for _, item := range items {
			value := strings.TrimSpace(item.Value)
			switch item.Key {
			case "prepaid_amount_usd":
				if parsed, parseErr := strconv.ParseFloat(value, 64); parseErr == nil && parsed >= 0 {
					prepaidAmountUSD = parsed
				}
			case "display_currency":
				if value == "USD" || value == "CNY" {
					displayCurrency = value
				}

			}
		}
	}
	return BillingConfigResponse{
		Mode:                 "usage",
		PrepaidAmountUSD:     prepaidAmountUSD,
		PrepaidAmountNanousd: usdToNanousd(prepaidAmountUSD),
		DisplayCurrency:      displayCurrency,
	}, nil
}

// PatchBillingConfig godoc
// @Summary 管理员更新计费配置
// @Description 更新按量计费预留金额和显示币种
// @Tags admin-billing
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param body body BillingConfigRequest true "计费配置"
// @Success 200 {object} BillingConfigResponseDoc
// @Failure 400 {object} ErrorDoc
// @Failure 500 {object} ErrorDoc
// @Router /admin/billing/config [patch]
func (h *Handler) PatchBillingConfig(c *gin.Context) {
	var req BillingConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.InvalidRequestBody(c, err)
		return
	}
	if h.settings == nil {
		response.ErrorFrom(c, http.StatusInternalServerError, errSettingsServiceUnavailable)
		return
	}
	var patches []appsettings.PatchItem
	if req.PrepaidAmountUSD != nil {
		patches = append(patches, appsettings.PatchItem{
			Namespace: "billing",
			Key:       "prepaid_amount_usd",
			Value:     strconv.FormatFloat(*req.PrepaidAmountUSD, 'f', -1, 64),
		})
	}
	if req.DisplayCurrency != nil {
		patches = append(patches, appsettings.PatchItem{
			Namespace: "billing",
			Key:       "display_currency",
			Value:     strings.TrimSpace(*req.DisplayCurrency),
		})
	}
	if _, err := h.settings.BatchUpdate(c.Request.Context(), patches); err != nil {
		if errors.Is(err, appsettings.ErrInvalidSetting) {
			writeSettingsValidationError(c, err)
		} else {
			response.InternalError(c, err)
		}
		return
	}

	userID := middleware.MustUserID(c)
	h.recordAudit(
		c,
		userID,
		"update_billing_config",
		"billing_config",
		"billing",
		map[string]any{
			"prepaid_amount_usd": req.PrepaidAmountUSD,
			"display_currency":   req.DisplayCurrency,
		},
	)

	config, err := h.loadBillingConfig(c.Request.Context())
	if err != nil {
		response.InternalError(c, err)
		return
	}
	response.Success(c, BillingConfigDataResponse{Config: config})
}

func writeSettingsValidationError(c *gin.Context, err error) {
	var validationErr *appsettings.SettingValidationError
	if errors.As(err, &validationErr) {
		details := validationErr.Details()
		response.ErrorWithDetails(c, http.StatusBadRequest, validationErr.Code(), settingValidationDetailsResponse{
			Field:  details.Field,
			Fields: append([]string(nil), details.Fields...),
			Rule:   details.Rule,
			Param:  details.Param,
		})
		return
	}
	response.ErrorFrom(c, http.StatusBadRequest, err)
}

type settingValidationDetailsResponse struct {
	Field  string   `json:"field,omitempty"`
	Fields []string `json:"fields,omitempty"`
	Rule   string   `json:"rule"`
	Param  string   `json:"param,omitempty"`
}

// GetBillingAccount godoc
// @Summary 获取按量计费账户
// @Description 查询当前用户按量余额
// @Tags billing
// @Accept json
// @Produce json
// @Security BearerAuth
// @Success 200 {object} BillingAccountResponseDoc
// @Failure 500 {object} ErrorDoc
// @Router /billing/account [get]
func (h *Handler) GetBillingAccount(c *gin.Context) {
	account, err := h.service.GetBillingAccount(c.Request.Context(), middleware.MustUserID(c))
	if err != nil {
		response.InternalError(c, err)
		return
	}
	response.Success(c, BillingAccountDataResponse{Account: toBillingAccountResponse(account)})
}

// UpdateBillingAccountBalance godoc
// @Summary 管理员设置用户按量余额
// @Description 设置指定用户的按量计费余额，金额单位为美元
// @Tags admin-billing
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param user_id path int true "用户ID"
// @Param body body UpdateBillingAccountBalanceRequest true "余额"
// @Success 200 {object} BillingAccountResponseDoc
// @Failure 400 {object} ErrorDoc
// @Failure 500 {object} ErrorDoc
// @Router /admin/billing/accounts/{user_id}/balance [patch]
func (h *Handler) UpdateBillingAccountBalance(c *gin.Context) {
	targetUserID, err := strconv.ParseUint(c.Param("user_id"), 10, strconv.IntSize)
	if err != nil || targetUserID == 0 {
		response.ErrorFrom(c, http.StatusBadRequest, errInvalidUserID)
		return
	}
	var req UpdateBillingAccountBalanceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.InvalidRequestBody(c, err)
		return
	}
	balanceUSD := *req.BalanceUSD
	actorUserID := middleware.MustUserID(c)
	account, err := h.service.SetBillingAccountBalance(c.Request.Context(), appbilling.BillingAccountBalanceInput{
		UserID:      uint(targetUserID),
		BalanceUSD:  balanceUSD,
		RefNo:       middleware.MustRequestID(c),
		Description: req.Description,
	})
	if err != nil {
		switch {
		case errors.Is(err, appbilling.ErrInvalidBillingAccountBalance):
			response.ErrorFrom(c, http.StatusBadRequest, err)
		default:
			response.InternalError(c, err)
		}
		return
	}
	h.recordAudit(
		c,
		actorUserID,
		"update_billing_balance",
		"billing_account",
		strconv.FormatUint(targetUserID, 10),
		map[string]any{
			"user_id":     targetUserID,
			"balance_usd": balanceUSD,
		},
	)
	response.Success(c, BillingAccountDataResponse{Account: toBillingAccountResponse(account)})
}

// GetBillingOverview godoc
// @Summary 获取当前用户计费概览
// @Description 查询当前计费方式、周期额度或按量余额
// @Tags billing
// @Accept json
// @Produce json
// @Security BearerAuth
// @Success 200 {object} BillingOverviewResponseDoc
// @Failure 500 {object} ErrorDoc
// @Router /billing/overview [get]
func (h *Handler) GetBillingOverview(c *gin.Context) {
	overview, err := h.service.GetBillingOverview(c.Request.Context(), middleware.MustUserID(c), time.Now())
	if err != nil {
		response.InternalError(c, err)
		return
	}
	response.Success(c, BillingOverviewDataResponse{Overview: toBillingOverviewResponse(overview)})
}

// ListUsage godoc
// @Summary 查询用量账单
// @Description 查询当前用户的每日用量与费用
// @Tags billing
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码（从 1 开始，默认 1）"
// @Param page_size query int false "每页数量（1-1000，默认 20）"
// @Param query query string false "搜索模型"
// @Param status query string false "状态筛选：free/billable"
// @Param sort query string false "排序：newest/oldest/tokens_desc/cost_desc/latency_desc"
// @Success 200 {object} UsageLedgerListResponseDoc
// @Failure 500 {object} ErrorDoc
// @Router /billing/usage [get]
func (h *Handler) ListUsage(c *gin.Context) {
	userID := middleware.MustUserID(c)
	page, pageSize := pagination.Parse(c.Query("page"), c.Query("page_size"))
	filter := appbilling.UsageListFilter{
		Query:  c.Query("query"),
		Status: c.Query("status"),
		Sort:   c.Query("sort"),
	}

	items, total, err := h.service.ListUsage(c.Request.Context(), userID, page, pageSize, filter)
	if err != nil {
		response.InternalError(c, err)
		return
	}
	usages := make([]UsageLedgerResponse, 0, len(items))
	for _, u := range items {
		usages = append(usages, toUsageLedgerResponse(u))
	}
	response.SuccessPage(c, total, usages)
}

// ListMonthlyUsage godoc
// @Summary 查询月度用量
// @Description 查询当前用户按月份聚合的用量与费用
// @Tags billing
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param months query int false "月份数量，默认近 12 个月"
// @Success 200 {object} UsageMonthlyListResponseDoc
// @Failure 500 {object} ErrorDoc
// @Router /billing/usage/monthly [get]
func (h *Handler) ListMonthlyUsage(c *gin.Context) {
	userID := middleware.MustUserID(c)
	months, err := strconv.Atoi(c.DefaultQuery("months", "12"))
	if err != nil || months <= 0 {
		months = 12
	}

	items, err := h.service.ListMonthlyUsage(c.Request.Context(), userID, months)
	if err != nil {
		response.InternalError(c, err)
		return
	}
	results := make([]UsageMonthlyResponse, 0, len(items))
	for _, item := range items {
		results = append(results, toUsageMonthlyResponse(item))
	}
	response.Success(c, results)
}

// ListDailyUsage godoc
// @Summary 查询每日用量
// @Description 查询当前用户按日期聚合的用量与费用
// @Tags billing
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param days query int false "天数"
// @Success 200 {object} UsageDailyListResponseDoc
// @Failure 500 {object} ErrorDoc
// @Router /billing/usage/daily [get]
func (h *Handler) ListDailyUsage(c *gin.Context) {
	userID := middleware.MustUserID(c)
	startDateText := strings.TrimSpace(c.Query("start_date"))
	endDateText := strings.TrimSpace(c.Query("end_date"))
	if startDateText != "" && endDateText != "" {
		startDate, startErr := time.Parse("2006-01-02", startDateText)
		endDate, endErr := time.Parse("2006-01-02", endDateText)
		if startErr != nil || endErr != nil {
			response.ErrorFrom(c, http.StatusBadRequest, errInvalidDailyUsageDateRange)
			return
		}
		items, err := h.service.ListDailyUsageRange(c.Request.Context(), userID, startDate, endDate)
		if err != nil {
			response.InternalError(c, err)
			return
		}
		results := make([]UsageDailyResponse, 0, len(items))
		for _, item := range items {
			results = append(results, toUsageDailyResponse(item))
		}
		response.Success(c, results)
		return
	}

	daysText := strings.TrimSpace(c.Query("days"))
	if daysText == "" {
		items, err := h.service.ListCurrentCycleDailyUsage(c.Request.Context(), userID, time.Now())
		if err != nil {
			response.InternalError(c, err)
			return
		}
		results := make([]UsageDailyResponse, 0, len(items))
		for _, item := range items {
			results = append(results, toUsageDailyResponse(item))
		}
		response.Success(c, results)
		return
	}

	days, err := strconv.Atoi(daysText)
	if err != nil || days <= 0 {
		response.ErrorFrom(c, http.StatusBadRequest, errInvalidDailyUsageDays)
		return
	}
	items, err := h.service.ListDailyUsage(c.Request.Context(), userID, days, time.Now())
	if err != nil {
		response.InternalError(c, err)
		return
	}
	results := make([]UsageDailyResponse, 0, len(items))
	for _, item := range items {
		results = append(results, toUsageDailyResponse(item))
	}
	response.Success(c, results)
}

// ListModelPricing godoc
// @Summary 管理员查询模型按量单价
// @Description 按平台模型名查询模型按量计费配置
// @Tags admin-billing
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param q query string false "搜索关键词"
// @Param page query int false "页码（从 1 开始，默认 1）"
// @Param page_size query int false "每页数量（1-1000，默认 20）"
// @Success 200 {object} ModelPricingListResponseDoc
// @Failure 500 {object} ErrorDoc
// @Router /admin/billing/model-prices [get]
func (h *Handler) ListModelPricing(c *gin.Context) {
	page, pageSize := pagination.Parse(c.Query("page"), c.Query("page_size"))
	items, total, err := h.service.ListModelPricing(
		c.Request.Context(),
		c.Query("q"),
		page,
		pageSize,
	)
	if err != nil {
		response.InternalError(c, err)
		return
	}
	results := make([]ModelPricingResponse, 0, len(items))
	for _, item := range items {
		results = append(results, toModelPricingResponse(item))
	}
	response.SuccessPage(c, total, results)
}

// UpsertModelPricing godoc
// @Summary 管理员保存模型按量单价
// @Description 按平台模型名创建或更新模型按量计费配置，金额单位为美元
// @Tags admin-billing
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param body body UpsertModelPricingRequest true "模型单价"
// @Success 200 {object} ModelPricingDataResponse
// @Failure 400 {object} ErrorDoc
// @Failure 500 {object} ErrorDoc
// @Router /admin/billing/model-prices [put]
func (h *Handler) UpsertModelPricing(c *gin.Context) {
	var req UpsertModelPricingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.InvalidRequestBody(c, err)
		return
	}
	platformModelName := strings.TrimSpace(req.PlatformModelName)
	if platformModelName == "" {
		response.ErrorFrom(c, http.StatusBadRequest, errPlatformModelNameRequired)
		return
	}
	req.PlatformModelName = platformModelName

	item, err := h.service.UpsertModelPricing(c.Request.Context(), modelPricingInputFromRequest(req))
	if err != nil {
		if errors.Is(err, appbilling.ErrInvalidModelPricing) {
			response.ErrorFrom(c, http.StatusBadRequest, err)
			return
		}
		response.InternalError(c, err)
		return
	}

	userID := middleware.MustUserID(c)
	h.recordAudit(
		c,
		userID,
		"upsert_model_pricing",
		"billing_model_price",
		platformModelName,
		map[string]any{
			"platform_model_name": platformModelName,
			"currency":            req.Currency,
		},
	)

	response.Success(c, ModelPricingDataResponse{
		ModelPricing: toModelPricingResponse(*item),
	})
}
