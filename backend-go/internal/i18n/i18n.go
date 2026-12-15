package i18n

import "strings"

// Translator provides lightweight message localisation for API responses.
// The roadmap "多语言支持" item is implemented at the API layer, and the Vue
// front-end can request /api/i18n/{lang} for the full catalog.
type Translator struct {
	catalogs map[string]map[string]string
}

func New() *Translator {
	return &Translator{catalogs: map[string]map[string]string{
		"zh-CN": {
			"success": "操作成功", "login_success": "登录成功", "register_success": "注册成功",
			"card_not_found": "卡密不存在", "card_disabled": "卡密已停用", "card_expired": "卡密已过期",
			"card_used_up": "卡密次数已用尽", "invalid_api_key": "API密钥无效或已禁用",
			"unauthorized": "请先登录", "forbidden": "没有权限", "not_found": "资源不存在",
			"server_error": "服务器内部错误", "payment_success": "支付成功", "payment_failed": "支付失败",
		},
		"en-US": {
			"success": "Success", "login_success": "Login successful", "register_success": "Registration successful",
			"card_not_found": "Card not found", "card_disabled": "Card is disabled", "card_expired": "Card has expired",
			"card_used_up": "Card usage limit reached", "invalid_api_key": "Invalid or disabled API key",
			"unauthorized": "Login required", "forbidden": "Forbidden", "not_found": "Resource not found",
			"server_error": "Internal server error", "payment_success": "Payment successful", "payment_failed": "Payment failed",
		},
	}}
}

func Normalize(lang string) string {
	lang = strings.TrimSpace(strings.ToLower(lang))
	switch {
	case strings.HasPrefix(lang, "en"):
		return "en-US"
	case strings.HasPrefix(lang, "zh"):
		return "zh-CN"
	default:
		return "zh-CN"
	}
}

func (t *Translator) T(lang, key string) string {
	lang = Normalize(lang)
	if m, ok := t.catalogs[lang]; ok {
		if v, ok := m[key]; ok {
			return v
		}
	}
	return key
}

func (t *Translator) Catalog(lang string) map[string]string {
	lang = Normalize(lang)
	return t.catalogs[lang]
}

func (t *Translator) Languages() []string { return []string{"zh-CN", "en-US"} }
