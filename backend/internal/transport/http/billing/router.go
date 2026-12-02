package billing

import (
	"github.com/gin-gonic/gin"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/transport/http/middleware"
)

// RegisterRoutes 注册计费域路由。
func (m *Module) RegisterRoutes(authRequired *gin.RouterGroup, gate middleware.FeatureGate) {
	authRequired.GET("/billing/config", m.Handler.GetBillingConfig)
	authRequired.GET("/billing/account", m.Handler.GetBillingAccount)
	authRequired.GET("/billing/overview", m.Handler.GetBillingOverview)
	authRequired.GET("/billing/usage", m.Handler.ListUsage)
	authRequired.GET("/billing/usage/monthly", m.Handler.ListMonthlyUsage)
	authRequired.GET("/billing/usage/daily", m.Handler.ListDailyUsage)

}

// RegisterAdminRoutes 注册管理员侧计费路由。
func (m *Module) RegisterAdminRoutes(adminGroup *gin.RouterGroup, gate middleware.FeatureGate) {
	adminGroup.GET("/billing/config", m.Handler.GetBillingConfig)
	adminGroup.PATCH("/billing/config", m.Handler.PatchBillingConfig)
	adminGroup.GET("/billing/model-prices", m.Handler.ListModelPricing)
	adminGroup.PUT("/billing/model-prices", m.Handler.UpsertModelPricing)
	adminGroup.GET("/billing/official-pricing/openrouter", m.Handler.GetOpenRouterOfficialPricing)

	gating := adminGroup.Group("", gate.Require("billingGating"))
	gating.PATCH("/billing/accounts/:user_id/balance", m.Handler.UpdateBillingAccountBalance)
}
