package service

import (
	"errors"
	"fmt"
	"math/rand"
	"net/mail"
	"strings"
	"time"

	"gorm.io/gorm"

	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/util"
)

type AuthService struct{ Core *Core }

func NewAuthService(core *Core) *AuthService { return &AuthService{Core: core} }

type userInfo struct {
	ID          uint   `json:"id"`
	Username    string `json:"username"`
	Nickname    string `json:"nickname,omitempty"`
	Email       string `json:"email,omitempty"`
	Avatar      string `json:"avatar,omitempty"`
	Role        string `json:"role"`
	TotpEnabled bool   `json:"totpEnabled,omitempty"`
}

// LoginAdmin authenticates an administrator. Returns ErrTOTPRequired when the
// account has 2FA enabled but no code was supplied.
func (a *AuthService) LoginAdmin(username, password, totpCode, ip string) (map[string]any, error) {
	var admin model.Admin
	err := a.Core.DB.Where("username = ?", username).First(&admin).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && !util.VerifyPassword(password, admin.Password)) {
		return nil, NewAppError(400, "用户名或密码错误")
	}
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(admin.Password, "$2") {
		if hash, hashErr := util.HashPassword(password); hashErr == nil {
			a.Core.DB.Model(&admin).Update("password", hash)
		}
	}
	settings := &SettingsService{Core: a.Core}
	if settings.Get("authenticatorLogin", "false") == "true" && admin.TotpEnabled {
		if strings.TrimSpace(totpCode) == "" {
			return map[string]any{"requireTotp": true}, NewAppError(401, "TOTP_REQUIRED")
		}
		if !util.VerifyTOTP(admin.TotpSecret, totpCode) {
			return nil, NewAppError(400, "验证码错误")
		}
	}
	access, err := a.Core.JWT.AccessToken(admin.Username, util.JWTClaims{"role": "admin", "id": admin.ID})
	if err != nil {
		return nil, err
	}
	refresh, err := a.Core.JWT.RefreshToken(admin.Username, util.JWTClaims{"role": "admin", "id": admin.ID})
	if err != nil {
		return nil, err
	}
	now := time.Now()
	a.Core.DB.Model(&admin).Updates(map[string]any{"last_login": now, "access_token": access, "refresh_token": refresh})
	a.Core.Audit.Log(admin.ID, admin.Username, "login", "管理员登录", ip)
	return map[string]any{
		"userInfo":     userInfo{ID: admin.ID, Username: admin.Username, Email: admin.Email, Role: "admin", TotpEnabled: admin.TotpEnabled},
		"token":        access,
		"refreshToken": refresh,
	}, nil
}

func (a *AuthService) LoginUser(username, password, ip, userAgent string) (map[string]any, error) {
	var user model.User
	err := a.Core.DB.Where("(username = ? OR email = ?) AND status = 1", username, username).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && !util.VerifyPassword(password, user.Password)) {
		return nil, NewAppError(400, "用户名或密码错误")
	}
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(user.Password, "$2") {
		if hash, hashErr := util.HashPassword(password); hashErr == nil {
			a.Core.DB.Model(&user).Update("password", hash)
		}
	}
	access, _ := a.Core.JWT.AccessToken(user.Username, util.JWTClaims{"role": "user", "id": user.ID})
	refresh, _ := a.Core.JWT.RefreshToken(user.Username, util.JWTClaims{"role": "user", "id": user.ID})
	now := time.Now()
	a.Core.DB.Model(&user).Updates(map[string]any{
		"last_login_time": now, "last_login_ip": ip,
		"login_count": gorm.Expr("login_count + 1"), "access_token": access, "refresh_token": refresh,
	})
	a.Core.DB.Create(&model.UserSession{
		UserID: user.ID, SessionToken: refresh, DeviceInfo: deviceName(userAgent),
		IPAddress: ip, UserAgent: userAgent, ExpiresAt: now.Add(a.Core.JWT.RefreshTTL),
		CreateTime: &now, LastActivity: &now,
	})
	return map[string]any{
		"userInfo":     userInfo{ID: user.ID, Username: user.Username, Nickname: user.Nickname, Email: user.Email, Avatar: user.Avatar, Role: "user"},
		"token":        access,
		"refreshToken": refresh,
	}, nil
}

func deviceName(ua string) string {
	switch {
	case strings.Contains(strings.ToLower(ua), "micromessenger"):
		return "微信小程序"
	case strings.Contains(strings.ToLower(ua), "mobile"):
		return "移动端"
	case strings.Contains(strings.ToLower(ua), "mac"):
		return "macOS"
	case strings.Contains(strings.ToLower(ua), "windows"):
		return "Windows"
	default:
		return "Web"
	}
}

func (a *AuthService) Refresh(refreshToken string) (map[string]any, error) {
	claims, err := a.Core.JWT.Parse(refreshToken)
	if err != nil || util.ClaimString(claims, "type") != "refresh" {
		return nil, NewAppError(401, "刷新令牌无效或已过期")
	}
	role := util.ClaimString(claims, "role")
	subject := util.ClaimString(claims, "sub")
	if role == "admin" {
		var admin model.Admin
		if err := a.Core.DB.Where("username = ? AND refresh_token = ?", subject, refreshToken).First(&admin).Error; err != nil {
			return nil, NewAppError(401, "刷新令牌无效或已过期")
		}
		token, _ := a.Core.JWT.AccessToken(admin.Username, util.JWTClaims{"role": "admin", "id": admin.ID})
		return map[string]any{"token": token, "refreshToken": refreshToken}, nil
	}
	var user model.User
	if err := a.Core.DB.Where("username = ? AND refresh_token = ? AND status = 1", subject, refreshToken).First(&user).Error; err != nil {
		return nil, NewAppError(401, "刷新令牌无效或已过期")
	}
	token, _ := a.Core.JWT.AccessToken(user.Username, util.JWTClaims{"role": "user", "id": user.ID})
	return map[string]any{"token": token, "refreshToken": refreshToken}, nil
}

func (a *AuthService) Logout(id uint, role string) error {
	if role == "admin" {
		return a.Core.DB.Model(&model.Admin{}).Where("id = ?", id).Updates(map[string]any{"access_token": "", "refresh_token": ""}).Error
	}
	a.Core.DB.Where("user_id = ?", id).Delete(&model.UserSession{})
	return a.Core.DB.Model(&model.User{}).Where("id = ?", id).Updates(map[string]any{"access_token": "", "refresh_token": ""}).Error
}

func (a *AuthService) GetUserInfo(id uint, role string) (any, error) {
	if role == "admin" {
		var admin model.Admin
		if err := a.Core.DB.First(&admin, id).Error; err != nil {
			return nil, NewAppError(404, "用户不存在")
		}
		return userInfo{ID: admin.ID, Username: admin.Username, Email: admin.Email, Role: "admin", TotpEnabled: admin.TotpEnabled}, nil
	}
	var user model.User
	if err := a.Core.DB.First(&user, id).Error; err != nil {
		return nil, NewAppError(404, "用户不存在")
	}
	return userInfo{ID: user.ID, Username: user.Username, Nickname: user.Nickname, Email: user.Email, Avatar: user.Avatar, Role: "user"}, nil
}

func (a *AuthService) UpdateAdmin(id uint, username, password, email string) error {
	var admin model.Admin
	if err := a.Core.DB.First(&admin, id).Error; err != nil {
		return NewAppError(404, "管理员不存在")
	}
	updates := map[string]any{}
	if username != "" && username != admin.Username {
		var count int64
		a.Core.DB.Model(&model.Admin{}).Where("username = ? AND id <> ?", username, id).Count(&count)
		if count > 0 {
			return NewAppError(400, "用户名已存在")
		}
		updates["username"] = username
	}
	if email != "" {
		updates["email"] = email
	}
	if password != "" {
		hash, err := util.HashPassword(password)
		if err != nil {
			return err
		}
		updates["password"] = hash
	}
	return a.Core.DB.Model(&admin).Updates(updates).Error
}

func (a *AuthService) SendEmailCode(email, codeType string) (map[string]any, error) {
	email = strings.TrimSpace(email)
	if !validEmail(email) {
		return nil, NewAppError(400, "邮箱格式不正确")
	}
	if codeType == "" {
		codeType = "register"
	}
	var recent int64
	a.Core.DB.Model(&model.VerificationCode{}).Where("email = ? AND create_time > ?", email, time.Now().Add(-1*time.Hour)).Count(&recent)
	if recent >= 10 {
		return nil, NewAppError(429, "验证码发送过于频繁，请稍后再试")
	}
	var last model.VerificationCode
	if err := a.Core.DB.Where("email = ? AND type = ?", email, codeType).Order("create_time DESC").First(&last).Error; err == nil {
		if time.Since(last.CreateTime) < 60*time.Second {
			return nil, NewAppError(429, "请 60 秒后再试")
		}
	}
	if codeType == "register" {
		var count int64
		a.Core.DB.Model(&model.User{}).Where("email = ?", email).Count(&count)
		if count > 0 {
			return nil, NewAppError(400, "该邮箱已被注册")
		}
	}
	code := fmt.Sprintf("%06d", rand.New(rand.NewSource(time.Now().UnixNano())).Intn(1000000))
	vc := model.VerificationCode{Email: email, Code: code, Type: codeType, ExpireTime: time.Now().Add(5 * time.Minute), CreateTime: time.Now()}
	if err := a.Core.DB.Create(&vc).Error; err != nil {
		return nil, err
	}
	if err := a.Core.Mail.SendVerificationEmail(email, code, codeType); err != nil {
		return nil, NewAppError(500, "邮件发送失败: "+err.Error())
	}
	result := map[string]any{"message": "验证码已发送"}
	settings := &SettingsService{Core: a.Core}
	if (settings.Get("smtp_server", "") == "" || settings.Get("smtp_email", "") == "" || settings.Get("smtp_password", "") == "") && a.Core.Cfg.GinMode != "release" {
		result["devCode"] = code // development convenience only; never expose in release
	}
	return result, nil
}

func validEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email && strings.Contains(email, "@")
}

func (a *AuthService) verifyCode(email, code, codeType string) error {
	if code == "" {
		return NewAppError(400, "请输入邮箱验证码")
	}
	var vc model.VerificationCode
	err := a.Core.DB.Where("email = ? AND type = ?", email, codeType).Order("create_time DESC").First(&vc).Error
	if err != nil || vc.Code != code || time.Now().After(vc.ExpireTime) {
		return NewAppError(400, "验证码错误或已过期")
	}
	return nil
}

func (a *AuthService) Register(req model.RegisterRequest, ip string) (map[string]any, error) {
	code := req.EmailCode
	if code == "" {
		code = req.Code
	}
	if err := a.verifyCode(req.Email, code, "register"); err != nil {
		return nil, err
	}
	if req.Username == "" || req.Password == "" {
		return nil, NewAppError(400, "用户名和密码不能为空")
	}
	if len(req.Password) < 6 {
		return nil, NewAppError(400, "密码长度不能少于6位")
	}
	var count int64
	a.Core.DB.Model(&model.User{}).Where("username = ?", req.Username).Count(&count)
	if count > 0 {
		return nil, NewAppError(400, "用户名已存在")
	}
	a.Core.DB.Model(&model.User{}).Where("email = ?", req.Email).Count(&count)
	if count > 0 {
		return nil, NewAppError(400, "邮箱已被注册")
	}
	hash, err := util.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}
	nickname := req.Nickname
	if nickname == "" {
		nickname = req.Username
	}
	now := time.Now()
	user := model.User{Username: req.Username, Email: req.Email, Password: hash, Nickname: nickname, Phone: req.Phone,
		Status: 1, EmailVerified: 1, RegisterIP: ip, CreateTime: &now, UpdateTime: &now}
	if err := a.Core.DB.Create(&user).Error; err != nil {
		return nil, err
	}
	a.assignFirstAPIKey(user.ID)
	a.Core.DB.Where("email = ? AND type = ?", req.Email, "register").Delete(&model.VerificationCode{})
	a.Core.Mail.SendRegistrationSuccess(req.Email)
	a.Core.Hooks.Dispatch("user.registered", map[string]any{"userId": user.ID, "username": user.Username, "email": user.Email})
	return map[string]any{"id": user.ID, "username": user.Username}, nil
}

// RegisterBind completes an OAuth registration: the temporary register token
// carries socialUid/socialType claims issued by the OAuth callback.
func (a *AuthService) RegisterBind(req model.RegisterBindRequest, ip string) (map[string]any, error) {
	claims, err := a.Core.JWT.Parse(req.RegisterToken)
	if err != nil {
		return nil, NewAppError(400, "注册凭证无效或已过期")
	}
	socialUID := util.ClaimString(claims, "socialUid")
	socialType := util.ClaimString(claims, "socialType")
	if socialUID == "" || socialType == "" {
		return nil, NewAppError(400, "注册凭证无效")
	}
	if req.Username == "" || req.Password == "" {
		return nil, NewAppError(400, "用户名和密码不能为空")
	}
	if len(req.Password) < 6 {
		return nil, NewAppError(400, "密码长度不能少于6位")
	}
	var count int64
	a.Core.DB.Model(&model.User{}).Where("username = ?", req.Username).Count(&count)
	if count > 0 {
		return nil, NewAppError(400, "用户名已存在")
	}
	if req.Email != "" {
		a.Core.DB.Model(&model.User{}).Where("email = ?", req.Email).Count(&count)
		if count > 0 {
			return nil, NewAppError(400, "邮箱已被注册")
		}
	}
	hash, err := util.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}
	nickname := util.ClaimString(claims, "nickname")
	if nickname == "" {
		nickname = req.Username
	}
	now := time.Now()
	user := model.User{Username: req.Username, Email: req.Email, Password: hash, Nickname: nickname, Phone: req.Phone,
		Status: 1, EmailVerified: 1, RegisterIP: ip, CreateTime: &now, UpdateTime: &now}
	create := a.Core.DB
	if user.Email == "" {
		create = create.Omit("email")
	}
	if err := create.Create(&user).Error; err != nil {
		return nil, err
	}
	a.Core.DB.Create(&model.SocialUser{UserID: user.ID, SocialUID: socialUID, SocialType: socialType, CreateTime: now})
	a.assignFirstAPIKey(user.ID)
	access, _ := a.Core.JWT.AccessToken(user.Username, util.JWTClaims{"role": "user", "id": user.ID})
	refresh, _ := a.Core.JWT.RefreshToken(user.Username, util.JWTClaims{"role": "user", "id": user.ID})
	a.Core.DB.Model(&user).Updates(map[string]any{"access_token": access, "refresh_token": refresh,
		"last_login_time": now, "last_login_ip": ip, "login_count": 1})
	return map[string]any{"token": access, "refreshToken": refresh, "userInfo": map[string]any{
		"id": user.ID, "username": user.Username, "nickname": user.Nickname, "email": user.Email,
		"avatar": user.Avatar, "role": "user",
	}}, nil
}

func (a *AuthService) assignFirstAPIKey(userID uint) {
	var key model.ApiKey
	err := a.Core.DB.Where("id NOT IN (SELECT DISTINCT api_key_id FROM user_api_keys)").Order("id ASC").First(&key).Error
	if err == nil {
		a.Core.DB.Create(&model.UserAPIKey{UserID: userID, APIKeyID: key.ID, AssignTime: time.Now()})
	}
}

func (a *AuthService) SendResetCode(username, email string) (map[string]any, error) {
	var user model.User
	if err := a.Core.DB.Where("username = ? AND email = ?", username, email).First(&user).Error; err != nil {
		return nil, NewAppError(400, "用户名与邮箱不匹配")
	}
	return a.SendEmailCode(email, "reset_password")
}

func (a *AuthService) ResetPassword(req model.ResetPasswordRequest) error {
	code := req.Code
	if code == "" {
		code = req.EmailCode
	}
	// The legacy Vue form only submits username/code/password. Resolve the
	// account email from the username so the reset flow keeps working.
	if strings.TrimSpace(req.Email) == "" {
		var user model.User
		if err := a.Core.DB.Where("username = ?", req.Username).First(&user).Error; err != nil || user.Email == "" {
			return NewAppError(400, "用户不存在或未绑定邮箱")
		}
		req.Email = user.Email
	}
	if err := a.verifyCode(req.Email, code, "reset_password"); err != nil {
		return err
	}
	newPassword := req.NewPassword
	if newPassword == "" {
		newPassword = req.Password
	}
	if len(newPassword) < 6 {
		return NewAppError(400, "新密码长度不能少于6位")
	}
	hash, err := util.HashPassword(newPassword)
	if err != nil {
		return err
	}
	var user model.User
	if err := a.Core.DB.Where("username = ? AND email = ?", req.Username, req.Email).First(&user).Error; err != nil {
		return NewAppError(400, "用户不存在")
	}
	a.Core.DB.Model(&user).Update("password", hash)
	a.Core.DB.Where("email = ? AND type = ?", req.Email, "reset_password").Delete(&model.VerificationCode{})
	return nil
}

func (a *AuthService) TotpSetup(id uint, role string) (map[string]any, error) {
	var secret string
	if role == "admin" {
		var admin model.Admin
		if err := a.Core.DB.First(&admin, id).Error; err != nil {
			return nil, NewAppError(404, "管理员不存在")
		}
		if admin.TotpEnabled {
			return nil, NewAppError(400, "双重验证已启用，请先禁用后再重新设置")
		}
		secret = util.GenerateTOTPSecret()
		a.Core.DB.Model(&admin).Update("totp_secret", secret)
		return map[string]any{"secret": secret, "qrCode": util.TOTPQRCodeDataURI(secret, admin.Username, "XXG-KAMI")}, nil
	}
	var user model.User
	if err := a.Core.DB.First(&user, id).Error; err != nil {
		return nil, NewAppError(404, "用户不存在")
	}
	secret = util.GenerateTOTPSecret()
	a.Core.DB.Model(&user).Update("totp_secret", secret)
	return map[string]any{"secret": secret, "qrCode": util.TOTPQRCodeDataURI(secret, user.Username, "XXG-KAMI")}, nil
}

func (a *AuthService) TotpEnable(id uint, role, secret, code string) error {
	if role == "admin" {
		var admin model.Admin
		if err := a.Core.DB.First(&admin, id).Error; err != nil {
			return NewAppError(404, "管理员不存在")
		}
		if secret == "" {
			secret = admin.TotpSecret
		}
		if !util.VerifyTOTP(secret, code) {
			return NewAppError(400, "验证码错误")
		}
		return a.Core.DB.Model(&admin).Updates(map[string]any{"totp_secret": secret, "totp_enabled": true}).Error
	}
	return NewAppError(400, "用户暂不支持 TOTP")
}

func (a *AuthService) TotpDisable(id uint, role string) error {
	if role == "admin" {
		return a.Core.DB.Model(&model.Admin{}).Where("id = ?", id).Updates(map[string]any{"totp_enabled": false, "totp_secret": ""}).Error
	}
	return NewAppError(400, "用户暂不支持 TOTP")
}

// GenerateBindToken returns a short-lived social bind token (stored in memory
// for this single instance; Redis can be enabled later without changing API).
func (a *AuthService) GenerateBindToken(userID uint) string {
	token := util.RandomHex(16)
	settings := &SettingsService{Core: a.Core}
	_ = settings.Set(fmt.Sprintf("bind_token:%d", userID), token+"|"+time.Now().Add(5*time.Minute).Format(time.RFC3339))
	return token
}

func (a *AuthService) ValidateBindToken(userID uint, token string) bool {
	settings := &SettingsService{Core: a.Core}
	raw := settings.Get(fmt.Sprintf("bind_token:%d", userID), "")
	parts := strings.SplitN(raw, "|", 2)
	if len(parts) != 2 || parts[0] != token {
		return false
	}
	expire, err := time.Parse(time.RFC3339, parts[1])
	if err != nil || time.Now().After(expire) {
		return false
	}
	_ = settings.Set(fmt.Sprintf("bind_token:%d", userID), "")
	return true
}

func (a *AuthService) SendRecoveryCode(username string) (map[string]any, error) {
	var admin model.Admin
	if err := a.Core.DB.Where("username = ?", username).First(&admin).Error; err != nil || admin.Email == "" {
		return nil, NewAppError(400, "管理员不存在或未绑定邮箱")
	}
	return a.SendEmailCode(admin.Email, "totp_recovery")
}

func (a *AuthService) DisableTotpByRecovery(username, code string) error {
	var admin model.Admin
	if err := a.Core.DB.Where("username = ?", username).First(&admin).Error; err != nil {
		return NewAppError(400, "管理员不存在")
	}
	if err := a.verifyCode(admin.Email, code, "totp_recovery"); err != nil {
		return err
	}
	return a.Core.DB.Model(&admin).Updates(map[string]any{"totp_enabled": false, "totp_secret": ""}).Error
}

// Sessions lists active sessions for the user.
func (a *AuthService) Sessions(userID uint) []model.UserSession {
	var rows []model.UserSession
	a.Core.DB.Where("user_id = ? AND expires_at > ?", userID, time.Now()).Order("last_activity DESC").Find(&rows)
	return rows
}

func (a *AuthService) RevokeSession(userID, sessionID uint) error {
	return a.Core.DB.Where("id = ? AND user_id = ?", sessionID, userID).Delete(&model.UserSession{}).Error
}
