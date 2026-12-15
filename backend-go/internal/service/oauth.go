package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/util"
)

// OAuthService integrates the aggregated login provider used by the PHP/Java
// versions (connect.php protocol).
type OAuthService struct{ Core *Core }

type oauthResponse struct {
	Code      int    `json:"code"`
	Msg       string `json:"msg"`
	URL       string `json:"url"`
	SocialUID string `json:"social_uid"`
	Nickname  string `json:"nickname"`
	Avatar    string `json:"avatar"`
}

func (s *OAuthService) config() (apiURL, appID, appKey, callbackDomain string) {
	settings := &SettingsService{Core: s.Core}
	apiURL = strings.TrimRight(settings.Get("oauth_url", "https://baoxian18.com"), "/")
	appID = settings.Get("oauth_appid", "")
	appKey = settings.Get("oauth_appkey", "")
	callbackDomain = settings.Get("oauth_callback_domain", "")
	if callbackDomain == "" {
		callbackDomain = settings.Get("site_url", "http://localhost:5173")
	}
	if !strings.HasPrefix(callbackDomain, "http://") && !strings.HasPrefix(callbackDomain, "https://") {
		callbackDomain = "http://" + callbackDomain
	}
	callbackDomain = strings.TrimRight(callbackDomain, "/")
	return
}

func (s *OAuthService) GetLoginURL(providerType string) (string, error) {
	apiURL, appID, appKey, callbackDomain := s.config()
	state := util.RandomHex(16)
	query := url.Values{
		"act": {"login"}, "appid": {appID}, "appkey": {appKey}, "type": {providerType},
		"redirect_uri": {callbackDomain + "/api/oauth/callback"}, "state": {state},
	}
	req, _ := http.NewRequest(http.MethodGet, apiURL+"/connect.php?"+query.Encode(), nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return "", NewAppError(500, "获取登录地址失败: "+err.Error())
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var parsed oauthResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", NewAppError(500, "登录服务返回异常")
	}
	if parsed.Code != 0 || parsed.URL == "" {
		msg := parsed.Msg
		if msg == "" {
			msg = "获取登录地址失败"
		}
		return "", NewAppError(500, msg)
	}
	return parsed.URL, nil
}

func (s *OAuthService) HandleCallback(providerType, code string) (map[string]any, error) {
	apiURL, appID, appKey, _ := s.config()
	query := url.Values{"act": {"callback"}, "appid": {appID}, "appkey": {appKey}, "code": {code}}
	req, _ := http.NewRequest(http.MethodGet, apiURL+"/connect.php?"+query.Encode(), nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return nil, NewAppError(500, "登录失败: "+err.Error())
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var parsed oauthResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, NewAppError(500, "登录服务返回异常")
	}
	if parsed.Code != 0 || parsed.SocialUID == "" {
		msg := parsed.Msg
		if msg == "" {
			msg = "授权失败"
		}
		return nil, NewAppError(400, msg)
	}
	var social model.SocialUser
	err = s.Core.DB.Where("social_uid = ? AND social_type = ?", parsed.SocialUID, providerType).First(&social).Error
	if err != nil {
		registerToken, err := s.Core.JWT.Sign(util.JWTClaims{
			"socialUid": parsed.SocialUID, "socialType": providerType, "nickname": parsed.Nickname,
		}, "register", 10*time.Minute)
		if err != nil {
			return nil, err
		}
		return map[string]any{"needRegister": true, "registerToken": registerToken, "nickname": parsed.Nickname}, nil
	}
	var user model.User
	if err := s.Core.DB.First(&user, social.UserID).Error; err != nil {
		return nil, NewAppError(400, "绑定的用户不存在")
	}
	access, _ := s.Core.JWT.AccessToken(user.Username, util.JWTClaims{"role": "user", "id": user.ID})
	refresh, _ := s.Core.JWT.RefreshToken(user.Username, util.JWTClaims{"role": "user", "id": user.ID})
	now := time.Now()
	s.Core.DB.Model(&user).Updates(map[string]any{"last_login_time": now, "last_login_ip": "127.0.0.1",
		"login_count": user.LoginCount + 1, "access_token": access, "refresh_token": refresh})
	return map[string]any{"token": access, "refreshToken": refresh, "userInfo": map[string]any{
		"id": user.ID, "username": user.Username, "nickname": user.Nickname, "email": user.Email,
		"avatar": user.Avatar, "role": "user",
	}}, nil
}

func (s *OAuthService) CallbackURL(needRegister bool, token, refreshToken, nickname string) string {
	_, _, _, domain := s.config()
	if needRegister {
		return fmt.Sprintf("%s/#/oauth/callback?needRegister=true&registerToken=%s&nickname=%s", domain,
			url.QueryEscape(token), url.QueryEscape(nickname))
	}
	return fmt.Sprintf("%s/#/oauth/callback?token=%s&refreshToken=%s", domain, url.QueryEscape(token), url.QueryEscape(refreshToken))
}

func NewOAuthService(core *Core) *OAuthService { return &OAuthService{Core: core} }
