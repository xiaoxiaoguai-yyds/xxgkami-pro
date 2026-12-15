package handler

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/service"
	"xxgkami/backend/internal/util"
)

// ---- maintenance ----

func (h *Handler) MaintenanceStatus(c *gin.Context) {
	Success(c, service.NewMaintenanceService(h.Core).Get())
}

func (h *Handler) MaintenanceUpdate(c *gin.Context) {
	var settings model.MaintenanceSettings
	if err := c.ShouldBindJSON(&settings); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	if err := service.NewMaintenanceService(h.Core).Update(settings); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "更新成功", nil)
}

func (h *Handler) ClearCache(c *gin.Context) {
	if err := service.NewMaintenanceService(h.Core).ClearCache(); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "缓存清理成功", nil)
}

func (h *Handler) ClearLogs(c *gin.Context) {
	if err := service.NewMaintenanceService(h.Core).ClearLogs(); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "日志清理成功", nil)
}

func (h *Handler) CreateBackup(c *gin.Context) {
	path, err := service.NewBackupService(h.Core).CreateBackup()
	if err != nil {
		HandleError(c, err)
		return
	}
	h.audit(c, "backup.create", "创建数据库备份")
	SuccessMsg(c, "Backup created successfully", path)
}

// ---- online users ----

func (h *Handler) OnlineLogin(c *gin.Context) {
	var req struct {
		UserID   any    `json:"userId"`
		Username string `json:"username"`
		Nickname string `json:"nickname"`
	}
	_ = c.ShouldBindJSON(&req)
	h.Online.UserOnline(anyUint(req.UserID), req.Username, req.Nickname, c.GetString("sessionID"), c.ClientIP())
	c.String(200, "用户上线成功")
}

func (h *Handler) OnlineLogout(c *gin.Context) {
	var req struct {
		UserID any `json:"userId"`
	}
	_ = c.ShouldBindJSON(&req)
	h.Online.UserOffline(anyUint(req.UserID))
	c.String(200, "用户下线成功")
}

func (h *Handler) OnlineHeartbeat(c *gin.Context) {
	var req struct {
		UserID any `json:"userId"`
	}
	_ = c.ShouldBindJSON(&req)
	h.Online.UpdateActivity(anyUint(req.UserID))
	c.String(200, "活动时间更新成功")
}

func (h *Handler) OnlineCheck(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("userId"))
	Success(c, gin.H{"userId": id, "isOnline": h.Online.IsOnline(uint(id))})
}

func (h *Handler) OnlineList(c *gin.Context) {
	users := h.Online.List()
	Success(c, gin.H{"onlineCount": len(users), "onlineUsers": users, "lastCheck": time.Now().Format("2006-01-02 15:04:05")})
}

// ---- system monitor ----

func (h *Handler) monitorService() *service.SystemMonitorService {
	return service.NewSystemMonitorService(h.Core, h.Monitor)
}

func (h *Handler) MonitorDatabase(c *gin.Context) { c.JSON(200, h.monitorService().Database()) }
func (h *Handler) MonitorSystem(c *gin.Context)   { c.JSON(200, h.monitorService().System()) }
func (h *Handler) MonitorAPI(c *gin.Context)      { c.JSON(200, h.monitorService().API()) }
func (h *Handler) MonitorUsers(c *gin.Context)    { c.JSON(200, h.monitorService().Users(h.Online)) }
func (h *Handler) MonitorAll(c *gin.Context)      { c.JSON(200, h.monitorService().All(h.Online)) }

func (h *Handler) CheckUpdate(c *gin.Context) {
	// Version metadata is bundled with the Go release; avoid a third-party
	// network dependency during normal operation.
	c.Data(200, "application/json; charset=utf-8", []byte(`{"version":"2.0.0","latestVersion":"2.0.0","downloadUrl":"https://github.com/xiaoxiaoguai-yyds/xxgkami-pro","releaseNotes":"Go migration release"}`))
}

// ---- oauth ----

func (h *Handler) OAuthLogin(c *gin.Context) {
	provider := c.Param("type")
	c.SetCookie("oauth_type", provider, 300, "/", "", false, true)
	url, err := service.NewOAuthService(h.Core).GetLoginURL(provider)
	if err != nil {
		HandleError(c, err)
		return
	}
	c.Redirect(302, url)
}

func (h *Handler) OAuthCallback(c *gin.Context) {
	provider := c.Query("type")
	if provider == "" {
		provider, _ = c.Cookie("oauth_type")
	}
	if provider == "" {
		provider = "qq"
	}
	code := c.Query("code")
	result, err := service.NewOAuthService(h.Core).HandleCallback(provider, code)
	if err != nil {
		c.Redirect(302, "/#/oauth/callback?error="+err.Error())
		return
	}
	svc := service.NewOAuthService(h.Core)
	if need, _ := result["needRegister"].(bool); need {
		nick, _ := result["nickname"].(string)
		token, _ := result["registerToken"].(string)
		c.Redirect(302, svc.CallbackURL(true, token, "", nick))
		return
	}
	token, _ := result["token"].(string)
	refresh, _ := result["refreshToken"].(string)
	c.Redirect(302, svc.CallbackURL(false, token, refresh, ""))
}

// ---- payment ----

func (h *Handler) PaymentPay(c *gin.Context) {
	var req struct {
		OrderNo       string `json:"orderNo"`
		PaymentMethod string `json:"paymentMethod"`
	}
	_ = c.ShouldBindJSON(&req)
	var order model.Order
	if err := h.Core.DB.Where("order_no = ?", req.OrderNo).First(&order).Error; err != nil {
		Fail(c, 404, "订单不存在")
		return
	}
	url, err := service.NewPaymentService(h.Core).CreatePaymentURL(&order, req.PaymentMethod)
	if err != nil {
		Fail(c, 400, err.Error())
		return
	}
	c.JSON(200, gin.H{"success": true, "payUrl": url})
}

func (h *Handler) PaymentNotify(c *gin.Context) {
	params := map[string]string{}
	for k, v := range c.Request.URL.Query() {
		if len(v) > 0 {
			params[k] = v[0]
		}
	}
	if c.Request.Method == "POST" {
		_ = c.Request.ParseForm()
		for k, v := range c.Request.PostForm {
			if len(v) > 0 {
				params[k] = v[0]
			}
		}
	}
	if err := service.NewPaymentService(h.Core).HandleNotify(params); err != nil {
		c.String(200, "fail")
		return
	}
	c.String(200, "success")
}

func (h *Handler) PaymentReturn(c *gin.Context) {
	params := map[string]string{}
	for k, v := range c.Request.URL.Query() {
		if len(v) > 0 {
			params[k] = v[0]
		}
	}
	_ = service.NewPaymentService(h.Core).HandleNotify(params)
	site := (&service.SettingsService{Core: h.Core}).Get("site_url", "http://localhost:5173")
	site = util.TrimSiteURL(site)
	c.Redirect(302, site+"/#/user?payment=success")
}

// ---- webhook test ----

func (h *Handler) WebhookTest(c *gin.Context) {
	c.String(200, "Webhook received")
}
