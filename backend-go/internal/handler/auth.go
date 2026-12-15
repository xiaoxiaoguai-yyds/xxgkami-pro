package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/service"
	"xxgkami/backend/internal/util"
)

func (h *Handler) AdminLogin(c *gin.Context) {
	var req model.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	result, err := service.NewAuthService(h.Core).LoginAdmin(req.Username, req.Password, req.TotpCode, c.ClientIP())
	if err != nil {
		var appErr *service.AppError
		if result != nil && err.Error() == "TOTP_REQUIRED" {
			c.JSON(200, gin.H{"success": false, "message": "TOTP_REQUIRED", "data": result})
			return
		}
		if ok := asAppError(err, &appErr); ok {
			c.JSON(appErr.Code, gin.H{"success": false, "message": appErr.Message})
			return
		}
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "登录成功", result)
}

func (h *Handler) UserLogin(c *gin.Context) {
	var req model.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	result, err := service.NewAuthService(h.Core).LoginUser(req.Username, req.Password, c.ClientIP(), c.GetHeader("User-Agent"))
	if err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "登录成功", result)
}

func (h *Handler) RefreshToken(c *gin.Context) {
	var req model.TokenRefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.RefreshToken == "" {
		Fail(c, 400, "refreshToken 不能为空")
		return
	}
	result, err := service.NewAuthService(h.Core).Refresh(req.RefreshToken)
	if err != nil {
		HandleError(c, err)
		return
	}
	Success(c, result)
}

func (h *Handler) SendEmailCode(c *gin.Context) {
	var req model.EmailCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	result, err := service.NewAuthService(h.Core).SendEmailCode(req.Email, req.Type)
	if err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "验证码已发送", result)
}

func (h *Handler) Register(c *gin.Context) {
	var req model.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	result, err := service.NewAuthService(h.Core).Register(req, c.ClientIP())
	if err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "注册成功", result)
}

func (h *Handler) RegisterBind(c *gin.Context) {
	var req model.RegisterBindRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	result, err := service.NewAuthService(h.Core).RegisterBind(req, c.ClientIP())
	if err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "注册成功", result)
}

func (h *Handler) Logout(c *gin.Context) {
	id := claimID(c)
	role, _ := c.Get("role")
	roleStr, _ := role.(string)
	if id == 0 || roleStr == "" {
		Fail(c, 401, "请先登录")
		return
	}
	if err := service.NewAuthService(h.Core).Logout(id, roleStr); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "退出成功", nil)
}

func (h *Handler) UpdateAdmin(c *gin.Context) {
	var req struct {
		ID       uint   `json:"id"`
		Username string `json:"username"`
		Password string `json:"password"`
		Email    string `json:"email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	// Always update the authenticated administrator, never an arbitrary body id.
	req.ID = claimID(c)
	if req.ID == 0 {
		Fail(c, 401, "请先登录")
		return
	}
	if err := service.NewAuthService(h.Core).UpdateAdmin(req.ID, req.Username, req.Password, req.Email); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "管理员信息更新成功", nil)
}

func (h *Handler) UserInfo(c *gin.Context) {
	v, ok := c.Get("claims")
	if !ok {
		Fail(c, 401, "请先登录")
		return
	}
	cm, ok := v.(util.JWTClaims)
	if !ok {
		Fail(c, 401, "请先登录")
		return
	}
	id := util.ClaimInt(cm, "id")
	role := util.ClaimString(cm, "role")
	if id == 0 {
		Fail(c, 401, "请先登录")
		return
	}
	if role == "" {
		role = "user"
	}
	info, err := service.NewAuthService(h.Core).GetUserInfo(uint(id), role)
	if err != nil {
		HandleError(c, err)
		return
	}
	Success(c, info)
}

func (h *Handler) TotpSetup(c *gin.Context) {
	id := claimID(c)
	if id == 0 {
		Fail(c, 401, "请先登录")
		return
	}
	role, _ := c.Get("role")
	roleStr, _ := role.(string)
	result, err := service.NewAuthService(h.Core).TotpSetup(id, roleStr)
	if err != nil {
		HandleError(c, err)
		return
	}
	Success(c, result)
}

func (h *Handler) TotpEnable(c *gin.Context) {
	var req struct {
		Secret string `json:"secret"`
		Code   string `json:"code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	id := claimID(c)
	if id == 0 {
		Fail(c, 401, "请先登录")
		return
	}
	role, _ := c.Get("role")
	roleStr, _ := role.(string)
	if err := service.NewAuthService(h.Core).TotpEnable(id, roleStr, req.Secret, req.Code); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "两步验证已启用", nil)
}

func (h *Handler) TotpDisable(c *gin.Context) {
	id := claimID(c)
	if id == 0 {
		Fail(c, 401, "请先登录")
		return
	}
	role, _ := c.Get("role")
	roleStr, _ := role.(string)
	if err := service.NewAuthService(h.Core).TotpDisable(id, roleStr); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "两步验证已关闭", nil)
}

func (h *Handler) SendResetCode(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Email    string `json:"email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	result, err := service.NewAuthService(h.Core).SendResetCode(req.Username, req.Email)
	if err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "验证码已发送", result)
}

func (h *Handler) ResetPassword(c *gin.Context) {
	var req model.ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	if err := service.NewAuthService(h.Core).ResetPassword(req); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "密码重置成功", nil)
}

func (h *Handler) BindToken(c *gin.Context) {
	claims, ok := c.Get("claims")
	if !ok {
		Fail(c, 401, "请先登录")
		return
	}
	jc, ok := claims.(util.JWTClaims)
	if !ok {
		Fail(c, 401, "请先登录")
		return
	}
	id := util.ClaimInt(jc, "id")
	token := service.NewAuthService(h.Core).GenerateBindToken(uint(id))
	settings := &service.SettingsService{Core: h.Core}
	Success(c, gin.H{"token": token, "siteUrl": settings.Get("site_url", h.Core.Cfg.SiteURL)})
}

func (h *Handler) ValidateBindToken(c *gin.Context) {
	var req struct {
		UserID uint   `json:"userId"`
		Token  string `json:"token"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.UserID == 0 || req.Token == "" {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "参数错误"})
		return
	}
	if service.NewAuthService(h.Core).ValidateBindToken(req.UserID, req.Token) {
		c.JSON(http.StatusOK, gin.H{"success": true, "message": "验证成功"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": false, "message": "验证失败或Token已过期"})
}

func (h *Handler) SendRecoveryCode(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
	}
	_ = c.ShouldBindJSON(&req)
	result, err := service.NewAuthService(h.Core).SendRecoveryCode(req.Username)
	if err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "恢复码已发送", result)
}

func (h *Handler) DisableTotpByRecovery(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Code     string `json:"code"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := service.NewAuthService(h.Core).DisableTotpByRecovery(req.Username, req.Code); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "两步验证已关闭", nil)
}

func (h *Handler) Sessions(c *gin.Context) {
	claims, ok := c.Get("claims")
	if !ok {
		Fail(c, 401, "请先登录")
		return
	}
	cm, _ := claims.(util.JWTClaims)
	id := uint(util.ClaimInt(cm, "id"))
	Success(c, service.NewAuthService(h.Core).Sessions(id))
}

func (h *Handler) RevokeSession(c *gin.Context) {
	claims, ok := c.Get("claims")
	if !ok {
		Fail(c, 401, "请先登录")
		return
	}
	cm, _ := claims.(util.JWTClaims)
	id := uint(util.ClaimInt(cm, "id"))
	if err := service.NewAuthService(h.Core).RevokeSession(id, paramUint(c, "id")); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "会话已下线", nil)
}

func asAppError(err error, target **service.AppError) bool {
	if e, ok := err.(*service.AppError); ok {
		*target = e
		return true
	}
	return false
}
