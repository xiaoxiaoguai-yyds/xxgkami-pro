package handler

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"strconv"

	"xxgkami/backend/internal/service"
)

func (h *Handler) GetAllSettings(c *gin.Context) {
	values := (&service.SettingsService{Core: h.Core}).All()
	// Never expose credentials to anonymous visitors; the public home page
	// only needs presentation settings.
	role, _ := c.Get("role")
	isAdmin := role == "admin" || role == "super_admin"
	if !isAdmin {
		for _, key := range []string{"smtp_password", "epay_key", "oauth_appkey", "api_key", "wechat_appsecret"} {
			delete(values, key)
		}
	}
	SuccessMsg(c, "Success", values)
}

func (h *Handler) SaveSettings(c *gin.Context) {
	var raw map[string]any
	if err := c.ShouldBindJSON(&raw); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	values := make(map[string]string, len(raw))
	for k, v := range raw {
		values[k] = toStringValue(v)
	}
	if err := (&service.SettingsService{Core: h.Core}).Save(values); err != nil {
		HandleError(c, err)
		return
	}
	h.audit(c, "settings.save", "更新系统设置")
	SuccessMsg(c, "保存成功", nil)
}

func (h *Handler) TestEmail(c *gin.Context) {
	var raw map[string]any
	if err := c.ShouldBindJSON(&raw); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	req := make(map[string]string, len(raw))
	for k, v := range raw {
		req[k] = toStringValue(v)
	}
	to := req["to"]
	if to == "" {
		Fail(c, 400, "收件人不能为空")
		return
	}
	if err := h.Core.Mail.SendTestEmail(to, req); err != nil {
		Fail(c, 500, "发送失败: "+err.Error())
		return
	}
	c.String(200, "测试邮件发送成功")
}

func toStringValue(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}
