package service

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/util"
)

// WeChatService implements the roadmap "微信小程序/公众号" integration.
type WeChatService struct {
	Core *Core
}

// Access tokens are cached process-wide because WeChatService is constructed
// per request.
var (
	wechatCacheMu sync.Mutex
	wechatCache   = map[string]wechatToken{}
)

type wechatToken struct {
	Token     string
	ExpiresAt time.Time
}

func (s *WeChatService) Config() map[string]any {
	settings := &SettingsService{Core: s.Core}
	return map[string]any{
		"appId": settings.Get("wechat_appid", ""), "enabled": settings.Get("wechat_enabled", "false") == "true",
		"loginEnabled": settings.Get("wechat_login_enabled", "false") == "true",
	}
}

func (s *WeChatService) accessToken() (string, error) {
	wechatCacheMu.Lock()
	defer wechatCacheMu.Unlock()
	if t, ok := wechatCache["access_token"]; ok && time.Now().Before(t.ExpiresAt) {
		return t.Token, nil
	}
	settings := &SettingsService{Core: s.Core}
	appID := settings.Get("wechat_appid", "")
	secret := settings.Get("wechat_secret", "")
	if appID == "" || secret == "" {
		return "", fmt.Errorf("微信配置不完整")
	}
	resp, err := http.Get(fmt.Sprintf("https://api.weixin.qq.com/cgi-bin/token?grant_type=client_credential&appid=%s&secret=%s", appID, secret))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var parsed struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || parsed.AccessToken == "" {
		return "", fmt.Errorf("获取微信 access_token 失败: %s", parsed.ErrMsg)
	}
	wechatCache["access_token"] = wechatToken{Token: parsed.AccessToken, ExpiresAt: time.Now().Add(time.Duration(parsed.ExpiresIn-300) * time.Second)}
	return parsed.AccessToken, nil
}

func (s *WeChatService) JSSDKConfig(pageURL string) (map[string]any, error) {
	token, err := s.accessToken()
	if err != nil {
		return nil, err
	}
	ticketResp, err := http.Get("https://api.weixin.qq.com/cgi-bin/ticket/getticket?access_token=" + token + "&type=jsapi")
	if err != nil {
		return nil, err
	}
	defer ticketResp.Body.Close()
	body, _ := io.ReadAll(ticketResp.Body)
	var parsed struct {
		Ticket string `json:"ticket"`
	}
	_ = json.Unmarshal(body, &parsed)
	if parsed.Ticket == "" {
		return nil, fmt.Errorf("获取 jsapi_ticket 失败")
	}
	nonce := util.RandomAlnum(16)
	timestamp := fmt.Sprintf("%d", time.Now().Unix())
	raw := fmt.Sprintf("jsapi_ticket=%s&noncestr=%s&timestamp=%s&url=%s", parsed.Ticket, nonce, timestamp, pageURL)
	sum := sha1.Sum([]byte(raw))
	return map[string]any{"appId": (&SettingsService{Core: s.Core}).Get("wechat_appid", ""),
		"timestamp": timestamp, "nonceStr": nonce, "signature": hex.EncodeToString(sum[:])}, nil
}

func (s *WeChatService) Login(code string) (map[string]any, error) {
	settings := &SettingsService{Core: s.Core}
	appID := settings.Get("wechat_appid", "")
	secret := settings.Get("wechat_secret", "")
	if appID == "" || secret == "" {
		return nil, NewAppError(400, "微信登录未配置")
	}
	resp, err := http.Get(fmt.Sprintf("https://api.weixin.qq.com/sns/jscode2session?appid=%s&secret=%s&js_code=%s&grant_type=authorization_code",
		appID, secret, url.QueryEscape(code)))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var session struct {
		OpenID  string `json:"openid"`
		UnionID string `json:"unionid"`
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal(body, &session); err != nil || session.OpenID == "" {
		return nil, NewAppError(400, "微信登录失败: "+session.ErrMsg)
	}
	var social model.SocialUser
	if err := s.Core.DB.Where("social_uid = ? AND social_type = ?", session.OpenID, "wechat").First(&social).Error; err == nil {
		var user model.User
		if err := s.Core.DB.First(&user, social.UserID).Error; err == nil {
			return s.loginResult(&user)
		}
	}
	registerToken, _ := s.Core.JWT.Sign(util.JWTClaims{"socialUid": session.OpenID, "socialType": "wechat", "nickname": "微信用户"}, "register", 10*time.Minute)
	return map[string]any{"needRegister": true, "registerToken": registerToken, "nickname": "微信用户"}, nil
}

func (s *WeChatService) loginResult(user *model.User) (map[string]any, error) {
	access, _ := s.Core.JWT.AccessToken(user.Username, util.JWTClaims{"role": "user", "id": user.ID})
	refresh, _ := s.Core.JWT.RefreshToken(user.Username, util.JWTClaims{"role": "user", "id": user.ID})
	now := time.Now()
	s.Core.DB.Model(user).Updates(map[string]any{"last_login_time": now, "login_count": user.LoginCount + 1,
		"access_token": access, "refresh_token": refresh})
	return map[string]any{"token": access, "refreshToken": refresh, "userInfo": map[string]any{
		"id": user.ID, "username": user.Username, "nickname": user.Nickname, "avatar": user.Avatar, "role": "user"}}, nil
}

func (s *WeChatService) Bind(userID uint, code string) error {
	settings := &SettingsService{Core: s.Core}
	if settings.Get("wechat_appid", "") == "" {
		return NewAppError(400, "微信登录未配置")
	}
	resp, err := http.Get(fmt.Sprintf("https://api.weixin.qq.com/sns/jscode2session?appid=%s&secret=%s&js_code=%s&grant_type=authorization_code",
		settings.Get("wechat_appid", ""), settings.Get("wechat_secret", ""), url.QueryEscape(code)))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var session struct {
		OpenID string `json:"openid"`
	}
	_ = json.Unmarshal(body, &session)
	if session.OpenID == "" {
		return NewAppError(400, "微信授权失败")
	}
	var count int64
	s.Core.DB.Model(&model.SocialUser{}).Where("social_uid = ? AND social_type = ? AND user_id <> ?", session.OpenID, "wechat", userID).Count(&count)
	if count > 0 {
		return NewAppError(400, "该微信已绑定其他账号")
	}
	s.Core.DB.Where("user_id = ? AND social_type = ?", userID, "wechat").Delete(&model.SocialUser{})
	now := time.Now()
	return s.Core.DB.Create(&model.SocialUser{UserID: userID, SocialUID: session.OpenID, SocialType: "wechat", CreateTime: now}).Error
}

func NewWeChatService(core *Core) *WeChatService { return &WeChatService{Core: core} }
