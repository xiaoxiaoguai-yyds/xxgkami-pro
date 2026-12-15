package handler

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"xxgkami/backend/internal/middleware"
	"xxgkami/backend/internal/service"
	"xxgkami/backend/internal/util"
)

// Handler bundles shared services for all HTTP handlers.
type Handler struct {
	Core    *service.Core
	Monitor *service.MonitorService
	Online  *service.OnlineUserService
}

func New(core *service.Core, monitor *service.MonitorService, online *service.OnlineUserService) *Handler {
	return &Handler{Core: core, Monitor: monitor, Online: online}
}

func Success(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "操作成功", "data": data})
}

func SuccessMsg(c *gin.Context, message string, data any) {
	c.JSON(http.StatusOK, gin.H{"success": true, "message": message, "data": data})
}

func Fail(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"success": false, "message": message})
}

func HandleError(c *gin.Context, err error) {
	var appErr *service.AppError
	if errors.As(err, &appErr) {
		if appErr.Code >= 500 {
			log.Printf("[error] %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
			c.JSON(appErr.Code, gin.H{"success": false, "message": "服务器内部错误"})
			return
		}
		c.JSON(appErr.Code, gin.H{"success": false, "message": appErr.Message})
		return
	}
	log.Printf("[error] %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
	c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "服务器内部错误"})
}

func paramUint(c *gin.Context, name string) uint {
	v, _ := strconv.ParseUint(c.Param(name), 10, 64)
	return uint(v)
}

func claimID(c *gin.Context) uint {
	if v, ok := c.Get("claims"); ok {
		if cm, ok := v.(util.JWTClaims); ok {
			return uint(util.ClaimInt(cm, "id"))
		}
	}
	return 0
}

func anyUint(v any) uint {
	switch n := v.(type) {
	case float64:
		return uint(n)
	case int:
		return uint(n)
	case string:
		i, _ := strconv.ParseUint(n, 10, 64)
		return uint(i)
	default:
		return 0
	}
}

func queryInt(c *gin.Context, name string, def int) int {
	v := c.Query(name)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// RegisterRoutes wires the complete HTTP surface (PHP-compatible endpoints,
// Java-compatible endpoints and the new roadmap APIs).
func (h *Handler) RegisterRoutes(r *gin.Engine) {
	r.Use(middleware.CORS(), middleware.I18n(h.Core), middleware.Metrics(h.Monitor), middleware.OptionalAuth(h.Core))

	r.GET("/health", h.Health)
	contextPath := h.Core.Cfg.ContextPath
	if contextPath == "" {
		contextPath = "/api"
	}
	r.GET(contextPath+"/health", h.Health)
	r.GET("/version", h.Version)

	api := r.Group(contextPath)
	{
		// ---- auth ----
		auth := api.Group("/auth")
		{
			auth.POST("/admin/login", middleware.RateLimit(10, time.Minute), h.AdminLogin)
			auth.POST("/user/login", middleware.RateLimit(10, time.Minute), h.UserLogin)
			auth.POST("/refresh", h.RefreshToken)
			auth.POST("/email-code", middleware.RateLimit(5, time.Minute), h.SendEmailCode)
			auth.POST("/register", middleware.RateLimit(5, time.Minute), h.Register)
			auth.POST("/register-bind", middleware.RateLimit(10, time.Minute), h.RegisterBind)
			auth.POST("/logout", h.Logout)
			auth.POST("/admin/update", middleware.RequireRole(h.Core, "admin", "super_admin"), h.UpdateAdmin)
			auth.GET("/user/info", h.UserInfo)
			auth.POST("/totp/setup", h.TotpSetup)
			auth.POST("/totp/enable", h.TotpEnable)
			auth.POST("/totp/disable", h.TotpDisable)
			auth.POST("/reset-code", middleware.RateLimit(5, time.Minute), h.SendResetCode)
			auth.POST("/reset-password", middleware.RateLimit(5, time.Minute), h.ResetPassword)
			auth.GET("/bind/token", h.BindToken)
			auth.POST("/bind/validate", h.ValidateBindToken)
			auth.POST("/totp/recovery-code", middleware.RateLimit(5, time.Minute), h.SendRecoveryCode)
			auth.POST("/totp/disable-by-recovery", middleware.RateLimit(5, time.Minute), h.DisableTotpByRecovery)
			auth.GET("/sessions", h.Sessions)
			auth.DELETE("/sessions/:id", h.RevokeSession)
		}

		// ---- monitor ----
		monitor := api.Group("/monitor", middleware.RequireRole(h.Core, "admin", "super_admin"))
		{
			monitor.GET("/database", h.MonitorDatabase)
			monitor.GET("/system", h.MonitorSystem)
			monitor.GET("/api", h.MonitorAPI)
			monitor.GET("/users", h.MonitorUsers)
			monitor.GET("/all", h.MonitorAll)
		}
		// Public: the System Info page fetches this with a plain fetch() and
		// does not attach the bearer token.
		api.GET("/monitor/check-update", h.CheckUpdate)

		// ---- admin users ----
		admin := api.Group("/admin", middleware.RequireRole(h.Core, "admin", "super_admin"))
		{
			admin.GET("/users", h.AdminListUsers)
			admin.POST("/users", h.AdminCreateUser)
			admin.PUT("/users/:id", h.AdminUpdateUser)
			admin.DELETE("/users/:id", h.AdminDeleteUser)
			admin.PUT("/users/:id/status", h.AdminUpdateUserStatus)

			admin.GET("/apikeys", h.ApiKeyList)
			admin.POST("/apikeys", h.ApiKeyCreate)
			admin.PUT("/apikeys/:id", h.ApiKeyUpdate)
			admin.DELETE("/apikeys/:id", h.ApiKeyDelete)
			admin.POST("/apikeys/:id/users", h.ApiKeyAssignUser)
			admin.DELETE("/apikeys/:id/users/:userId", h.ApiKeyUnassignUser)

			admin.GET("/audit-logs", h.AuditLogs)
			admin.GET("/sessions", h.AllSessions)

			admin.GET("/slides", h.AdminListSlides)
			admin.POST("/slides", h.AdminCreateSlide)
			admin.PUT("/slides/:id", h.AdminUpdateSlide)
			admin.DELETE("/slides/:id", h.AdminDeleteSlide)
			admin.GET("/features", h.AdminListFeatures)
			admin.POST("/features", h.AdminCreateFeature)
			admin.PUT("/features/:id", h.AdminUpdateFeature)
			admin.DELETE("/features/:id", h.AdminDeleteFeature)
			admin.POST("/upload", h.AdminUploadImage)
		}

		// ---- cards ----
		cards := api.Group("/cards")
		{
			cards.POST("/admin/create", middleware.RequireRole(h.Core, "admin", "super_admin"), h.CreateCards)
			cards.GET("/admin/all", middleware.RequireRole(h.Core, "admin", "super_admin"), h.ListAllCards)
			cards.PUT("/admin/:id", middleware.RequireRole(h.Core, "admin", "super_admin"), h.AdminUpdateCard)
			cards.PATCH("/admin/:id/status", middleware.RequireRole(h.Core, "admin", "super_admin"), h.AdminUpdateCardStatus)
			cards.GET("/apikey/:apiKeyId", middleware.RequireRole(h.Core, "admin", "super_admin"), h.ListCardsByAPIKey)
			cards.GET("/user/:userId", h.ListCardsByUser)
			cards.GET("/trend", middleware.RequireRole(h.Core, "admin", "super_admin"), h.CardTrend)
			cards.POST("/use", middleware.RateLimit(120, time.Minute), h.UseCard)
			cards.GET("/use", middleware.RateLimit(120, time.Minute), h.UseCard)
			cards.DELETE("/:id", middleware.RequireRole(h.Core, "admin", "super_admin"), h.DeleteCard)
			cards.GET("/detail/:id", middleware.RequireRole(h.Core, "admin", "super_admin"), h.CardDetail)
		}

		public := api.Group("/public")
		{
			public.GET("/cards/query", middleware.RateLimit(120, time.Minute), h.PublicCardQuery)
			public.POST("/cards/query", middleware.RateLimit(120, time.Minute), h.PublicCardQuery)
			public.POST("/cards/machine-bind/query", middleware.RateLimit(60, time.Minute), h.PublicMachineBindQuery)
			public.POST("/cards/machine-bind/unbind", middleware.RateLimit(30, time.Minute), h.PublicMachineUnbind)
			public.GET("/slides", h.PublicSlides)
			public.GET("/features", h.PublicFeatures)
			public.GET("/stats", h.PublicStats)
		}

		// Legacy PHP compatibility endpoints (original api/verify.php contract).
		api.GET("/verify.php", middleware.RateLimit(120, time.Minute), h.LegacyVerify)
		api.POST("/verify.php", middleware.RateLimit(120, time.Minute), h.LegacyVerify)
		api.GET("/query.php", middleware.RateLimit(120, time.Minute), h.LegacyQuery)
		api.POST("/query.php", middleware.RateLimit(120, time.Minute), h.LegacyQuery)

		// ---- settings ----
		settings := api.Group("/settings")
		{
			settings.GET("/all", h.GetAllSettings)
			settings.POST("/save", middleware.RequireRole(h.Core, "admin", "super_admin"), h.SaveSettings)
			settings.POST("/email/test", middleware.RequireRole(h.Core, "admin", "super_admin"), h.TestEmail)
		}

		// ---- stats ----
		stats := api.Group("/stats", middleware.RequireRole(h.Core, "admin", "super_admin"))
		stats.GET("/dashboard", h.DashboardStats)
		stats.GET("/user-activity", h.UserActivityStats)

		// ---- orders ----
		orders := api.Group("/orders")
		{
			orders.POST("", middleware.RateLimit(30, time.Minute), h.CreateOrder)
			orders.GET("", h.ListOrders)
			orders.GET("/admin/all", middleware.RequireRole(h.Core, "admin", "super_admin"), h.AdminListOrders)
			orders.POST("/admin/updateStatus", middleware.RequireRole(h.Core, "admin", "super_admin"), h.AdminUpdateOrderStatus)
		}

		// ---- pricing ----
		pricing := api.Group("/pricing")
		{
			pricing.GET("", h.ListPricing)
			pricing.POST("", middleware.RequireRole(h.Core, "admin", "super_admin"), h.CreatePricing)
			pricing.PUT("/:id", middleware.RequireRole(h.Core, "admin", "super_admin"), h.UpdatePricing)
			pricing.DELETE("/:id", middleware.RequireRole(h.Core, "admin", "super_admin"), h.DeletePricing)
		}

		// ---- user profile ----
		user := api.Group("/user")
		{
			user.GET("/profile", h.GetProfile)
			user.PUT("/profile", h.UpdateProfile)
			user.POST("/avatar", h.UploadAvatar)
			user.POST("/password", h.ChangePassword)
			user.GET("/social", h.GetSocialBindings)
			user.POST("/social/bind", h.BindSocial)
			user.POST("/social/unbind", h.UnbindSocial)
		}

		// ---- maintenance / backup ----
		api.GET("/maintenance/status", h.MaintenanceStatus)
		api.POST("/maintenance/update", middleware.RequireRole(h.Core, "admin", "super_admin"), h.MaintenanceUpdate)
		api.POST("/maintenance/clear-cache", middleware.RequireRole(h.Core, "admin", "super_admin"), h.ClearCache)
		api.POST("/maintenance/clear-logs", middleware.RequireRole(h.Core, "admin", "super_admin"), h.ClearLogs)
		api.POST("/backup/create", middleware.RequireRole(h.Core, "admin", "super_admin"), h.CreateBackup)
		api.GET("/backup/create", middleware.RequireRole(h.Core, "admin", "super_admin"), h.CreateBackup)

		// ---- online users ----
		online := api.Group("/online")
		{
			online.POST("/login", h.OnlineLogin)
			online.POST("/logout", h.OnlineLogout)
			online.POST("/heartbeat", h.OnlineHeartbeat)
			online.GET("/check/:userId", h.OnlineCheck)
			online.GET("/list", h.OnlineList)
		}

		// ---- oauth ----
		api.GET("/oauth/login/:type", h.OAuthLogin)
		api.GET("/oauth/callback", h.OAuthCallback)
		api.POST("/oauth/callback", h.OAuthCallback)

		// ---- payment ----
		api.POST("/payment/pay", h.PaymentPay)
		api.GET("/payment/notify", h.PaymentNotify)
		api.POST("/payment/notify", h.PaymentNotify)
		api.GET("/payment/return", h.PaymentReturn)
		api.POST("/payment/return", h.PaymentReturn)

		// ---- open api / custom interface / webhook test ----
		v1 := api.Group("/v1")
		{
			v1.POST("/use_card", middleware.RateLimit(120, time.Minute), h.OpenAPIUseCard)
			v1.GET("/use_card", middleware.RateLimit(120, time.Minute), h.OpenAPIUseCard)
		}
		api.GET("/custom/use", middleware.RateLimit(120, time.Minute), h.CustomUse)
		api.POST("/custom/use", middleware.RateLimit(120, time.Minute), h.CustomUse)
		api.GET("/custom/:apiKey/use", middleware.RateLimit(120, time.Minute), h.CustomUse)
		api.POST("/custom/:apiKey/use", middleware.RateLimit(120, time.Minute), h.CustomUse)
		api.GET("/callback", h.WebhookTest)
		api.POST("/callback", h.WebhookTest)

		// ---- roadmap: analytics / AI / wechat / plugins / blockchain / tenants ----
		h.registerAdvancedRoutes(api)
	}
}

func (h *Handler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "xxgkami-go", "time": nowString()})
}

func (h *Handler) Version(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"version": "2.0.0", "name": "XXG卡密系统 Go 版", "phpCompat": true})
}

func nowString() string { return time.Now().Format("2006-01-02 15:04:05") }
