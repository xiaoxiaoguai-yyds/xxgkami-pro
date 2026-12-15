package handler

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"

	"xxgkami/backend/internal/middleware"
	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/service"
)

func (h *Handler) registerAdvancedRoutes(api *gin.RouterGroup) {
	// Administrative advanced features require an admin token. Public
	// integration endpoints (WeChat login/config, i18n, OpenAPI docs, OAuth
	// token exchange) remain open below.
	secure := api.Group("", middleware.RequireRole(h.Core, "admin", "super_admin"))
	// advanced analytics
	secure.GET("/analytics/overview", h.AnalyticsOverview)
	secure.GET("/analytics/trend", h.AnalyticsTrend)
	secure.GET("/analytics/retention", h.AnalyticsRetention)
	secure.GET("/analytics/export", h.AnalyticsExport)
	// ai assistant
	secure.POST("/ai/chat", h.AIChat)
	secure.GET("/ai/recommend", h.AIRecommend)
	secure.GET("/ai/analyze", h.AIAnalyze)
	// wechat
	api.GET("/wechat/config", h.WeChatConfig)
	api.GET("/wechat/js-config", h.WeChatJSConfig)
	api.POST("/wechat/login", middleware.RateLimit(30, time.Minute), h.WeChatLogin)
	api.POST("/wechat/bind", middleware.RateLimit(30, time.Minute), h.WeChatBind)
	// plugin system
	plugins := secure.Group("/plugins")
	{
		plugins.GET("", h.PluginList)
		plugins.GET("/hooks", h.PluginHooks)
		plugins.POST("", h.PluginCreate)
		plugins.PUT("/:id", h.PluginUpdate)
		plugins.DELETE("/:id", h.PluginDelete)
		plugins.POST("/:id/toggle", h.PluginToggle)
	}
	// blockchain
	secure.GET("/blockchain/blocks", h.BlockchainBlocks)
	secure.GET("/blockchain/verify", h.BlockchainVerify)
	secure.POST("/blockchain/anchor", h.BlockchainAnchor)
	// multi tenant / open platform
	secure.GET("/tenants", h.TenantList)
	secure.POST("/tenants", h.TenantCreate)
	secure.PUT("/tenants/:id", h.TenantUpdate)
	secure.DELETE("/tenants/:id", h.TenantDelete)
	secure.GET("/oauth-clients", h.OAuthClientList)
	secure.POST("/oauth-clients", h.OAuthClientCreate)
	secure.PUT("/oauth-clients/:id", h.OAuthClientUpdate)
	secure.DELETE("/oauth-clients/:id", h.OAuthClientDelete)
	api.POST("/oauth/token", middleware.RateLimit(30, time.Minute), h.OAuthToken)
	// internationalisation
	api.GET("/i18n/languages", h.I18nLanguages)
	api.GET("/i18n/messages", h.I18nMessages)
	// open platform docs
	api.GET("/openapi/docs", h.OpenAPIDocs)
}

func (h *Handler) AnalyticsOverview(c *gin.Context) {
	Success(c, (&service.AnalyticsService{Core: h.Core}).Overview(queryInt(c, "days", 30)))
}

func (h *Handler) AnalyticsTrend(c *gin.Context) {
	Success(c, (&service.AnalyticsService{Core: h.Core}).Trend(queryInt(c, "days", 30)))
}

func (h *Handler) AnalyticsRetention(c *gin.Context) {
	Success(c, (&service.AnalyticsService{Core: h.Core}).Retention())
}

func (h *Handler) AnalyticsExport(c *gin.Context) {
	days := queryInt(c, "days", 30)
	csv := (&service.AnalyticsService{Core: h.Core}).ExportCSV(days)
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=analytics_%s.csv", time.Now().Format("20060102")))
	c.Data(200, "text/csv; charset=utf-8", []byte(csv))
}

func (h *Handler) AIChat(c *gin.Context) {
	var req struct {
		Message string `json:"message"`
	}
	_ = c.ShouldBindJSON(&req)
	result := (&service.AIService{Core: h.Core}).Chat(req.Message)
	Success(c, result)
}

func (h *Handler) AIRecommend(c *gin.Context) {
	userID := uint(queryInt(c, "userId", 0))
	if userID == 0 {
		userID = h.currentUserID(c)
	}
	Success(c, (&service.AIService{Core: h.Core}).Recommend(userID))
}

func (h *Handler) AIAnalyze(c *gin.Context) {
	Success(c, (&service.AIService{Core: h.Core}).Analyze())
}

func (h *Handler) WeChatConfig(c *gin.Context) {
	Success(c, service.NewWeChatService(h.Core).Config())
}

func (h *Handler) WeChatJSConfig(c *gin.Context) {
	pageURL := c.Query("url")
	if pageURL == "" {
		pageURL = (&service.SettingsService{Core: h.Core}).Get("site_url", "http://localhost:5173")
	}
	result, err := service.NewWeChatService(h.Core).JSSDKConfig(pageURL)
	if err != nil {
		HandleError(c, err)
		return
	}
	Success(c, result)
}

func (h *Handler) WeChatLogin(c *gin.Context) {
	var req struct {
		Code string `json:"code"`
	}
	_ = c.ShouldBindJSON(&req)
	result, err := service.NewWeChatService(h.Core).Login(req.Code)
	if err != nil {
		HandleError(c, err)
		return
	}
	Success(c, result)
}

func (h *Handler) WeChatBind(c *gin.Context) {
	id := h.currentUserID(c)
	if id == 0 {
		Fail(c, 401, "请先登录")
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := service.NewWeChatService(h.Core).Bind(id, req.Code); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "微信绑定成功", nil)
}

func (h *Handler) PluginList(c *gin.Context) {
	Success(c, (&service.PluginService{Core: h.Core}).List())
}

func (h *Handler) PluginHooks(c *gin.Context) {
	Success(c, service.PluginHooks)
}

func (h *Handler) PluginCreate(c *gin.Context) {
	var req model.PluginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	plugin, err := (&service.PluginService{Core: h.Core}).Create(req)
	if err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "插件创建成功", plugin)
}

func (h *Handler) PluginUpdate(c *gin.Context) {
	var req model.PluginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	if err := (&service.PluginService{Core: h.Core}).Update(paramUint(c, "id"), req); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "插件更新成功", nil)
}

func (h *Handler) PluginDelete(c *gin.Context) {
	if err := (&service.PluginService{Core: h.Core}).Delete(paramUint(c, "id")); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "插件删除成功", nil)
}

func (h *Handler) PluginToggle(c *gin.Context) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := (&service.PluginService{Core: h.Core}).Toggle(paramUint(c, "id"), req.Enabled); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "插件状态已更新", nil)
}

func (h *Handler) BlockchainBlocks(c *gin.Context) {
	Success(c, (&service.BlockchainService{Core: h.Core}).Blocks(queryInt(c, "limit", 100)))
}

func (h *Handler) BlockchainVerify(c *gin.Context) {
	Success(c, (&service.BlockchainService{Core: h.Core}).Verify())
}

func (h *Handler) BlockchainAnchor(c *gin.Context) {
	if err := (&service.BlockchainService{Core: h.Core}).Anchor(); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "锚定成功", nil)
}

func (h *Handler) TenantList(c *gin.Context) {
	Success(c, (&service.TenantService{Core: h.Core}).List())
}

func (h *Handler) TenantCreate(c *gin.Context) {
	var req struct {
		Name string `json:"name"`
		Code string `json:"code"`
		Plan string `json:"plan"`
	}
	_ = c.ShouldBindJSON(&req)
	tenant, err := (&service.TenantService{Core: h.Core}).Create(req.Name, req.Code, req.Plan)
	if err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "租户创建成功", tenant)
}

func (h *Handler) TenantUpdate(c *gin.Context) {
	var req struct {
		Name   string `json:"name"`
		Plan   string `json:"plan"`
		Status int    `json:"status"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := (&service.TenantService{Core: h.Core}).Update(paramUint(c, "id"), req.Name, req.Plan, req.Status); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "租户更新成功", nil)
}

func (h *Handler) TenantDelete(c *gin.Context) {
	if err := (&service.TenantService{Core: h.Core}).Delete(paramUint(c, "id")); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "租户删除成功", nil)
}

func (h *Handler) OAuthClientList(c *gin.Context) {
	clients := (&service.TenantService{Core: h.Core}).ListClients()
	for i := range clients {
		clients[i].ClientSecret = ""
	}
	Success(c, clients)
}

func (h *Handler) OAuthClientCreate(c *gin.Context) {
	var req model.OAuthClientRequest
	_ = c.ShouldBindJSON(&req)
	client, err := (&service.TenantService{Core: h.Core}).CreateClient(req)
	if err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "应用创建成功", client)
}

func (h *Handler) OAuthClientUpdate(c *gin.Context) {
	var req model.OAuthClientRequest
	_ = c.ShouldBindJSON(&req)
	if err := (&service.TenantService{Core: h.Core}).UpdateClient(paramUint(c, "id"), req); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "应用更新成功", nil)
}

func (h *Handler) OAuthClientDelete(c *gin.Context) {
	if err := (&service.TenantService{Core: h.Core}).DeleteClient(paramUint(c, "id")); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "应用删除成功", nil)
}

func (h *Handler) OAuthToken(c *gin.Context) {
	clientID := c.PostForm("client_id")
	clientSecret := c.PostForm("client_secret")
	if clientID == "" {
		var req struct {
			ClientID     string `json:"client_id"`
			ClientSecret string `json:"client_secret"`
		}
		_ = c.ShouldBindJSON(&req)
		clientID, clientSecret = req.ClientID, req.ClientSecret
	}
	result, err := (&service.TenantService{Core: h.Core}).ClientCredentials(clientID, clientSecret)
	if err != nil {
		HandleError(c, err)
		return
	}
	c.JSON(200, result)
}

func (h *Handler) I18nLanguages(c *gin.Context) {
	Success(c, h.Core.I18n.Languages())
}

func (h *Handler) I18nMessages(c *gin.Context) {
	lang := c.DefaultQuery("lang", "zh-CN")
	Success(c, h.Core.I18n.Catalog(lang))
}

func (h *Handler) OpenAPIDocs(c *gin.Context) {
	Success(c, gin.H{
		"title": "XXG KAMI Open API", "version": "2.0.0",
		"endpoints": []map[string]string{
			{"method": "POST", "path": "/api/v1/use_card", "description": "使用卡密（Header X-API-KEY）"},
			{"method": "GET", "path": "/api/v1/use_card", "description": "使用卡密（query api_key）"},
			{"method": "POST", "path": "/api/custom/{apiKey}/use", "description": "自定义接口"},
			{"method": "POST", "path": "/api/oauth/token", "description": "开放平台客户端凭证"},
		},
	})
}
