package handler

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/service"
	"xxgkami/backend/internal/util"
)

func (h *Handler) OpenAPIUseCard(c *gin.Context) {
	var req model.CardUseRequest
	if c.Request.Method == "GET" {
		req.CardKey = firstNonEmpty(c.Query("card_key"), c.Query("cardKey"))
		req.DeviceID = firstNonEmpty(c.Query("device_id"), c.Query("deviceId"))
		req.IPAddress = c.Query("ip_address")
		req.MachineCode = firstNonEmpty(c.Query("machine_code"), c.Query("machineCode"))
		req.APIKey = firstNonEmpty(c.Query("api_key"), c.Query("apiKey"))
	} else {
		_ = c.ShouldBindJSON(&req)
		req.Normalize()
	}
	apiKey := firstNonEmpty(c.GetHeader("X-API-KEY"), req.APIKey)
	if apiKey == "" {
		c.JSON(401, gin.H{"code": 401, "message": "API Key is required", "success": false})
		return
	}
	if req.CardKey == "" {
		c.JSON(400, gin.H{"code": 400, "message": "Card Key is required", "success": false})
		return
	}
	key, err := service.NewApiKeyService(h.Core).FindBySecret(apiKey)
	if err != nil {
		c.JSON(403, gin.H{"code": 403, "message": "Invalid API Key", "success": false})
		return
	}
	if key.Status != 1 {
		c.JSON(403, gin.H{"code": 403, "message": "API Key is disabled", "success": false})
		return
	}
	cardKey := req.CardKey
	// Advanced card keys are self-contained ($ separated) and never obfuscated.
	if key.EnableCardEncryption && !strings.Contains(cardKey, "$") {
		decoded, decodeErr := util.Deobfuscate(cardKey)
		if decodeErr != nil {
			c.JSON(400, gin.H{"code": 400, "message": "卡密格式错误或解密失败(Encrypted Card Key Required)", "success": false})
			return
		}
		cardKey = decoded
	}
	card, err := service.NewCardService(h.Core).UseCard(cardKey, req.DeviceID, firstNonEmpty(req.IPAddress, c.ClientIP()), apiKey, req.MachineCode, "web")
	if err != nil {
		c.JSON(400, gin.H{"code": 400, "message": err.Error(), "success": false})
		return
	}
	service.NewApiKeyService(h.Core).UpdateUsage(key.ID)
	safe := *card
	safe.EncryptedKey = ""
	c.JSON(200, gin.H{"code": 200, "message": "Card used successfully", "success": true, "data": safe})
}

type customParam struct {
	Key   string `json:"key"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

type customConfig struct {
	Params      []customParam `json:"params"`
	Response    []customParam `json:"response"`
	StatusCodes []customParam `json:"statusCodes"`
}

func (h *Handler) CustomUse(c *gin.Context) {
	values := map[string]string{}
	for k, v := range c.Request.URL.Query() {
		if len(v) > 0 {
			values[k] = v[0]
		}
	}
	if c.Request.Method == "POST" {
		if strings.Contains(strings.ToLower(c.ContentType()), "json") {
			var body map[string]any
			if err := c.ShouldBindJSON(&body); err == nil {
				for k, v := range body {
					values[k] = fmt.Sprint(v)
				}
			}
		} else {
			_ = c.Request.ParseForm()
			for k, v := range c.Request.PostForm {
				if len(v) > 0 {
					values[k] = v[0]
				}
			}
		}
	}
	apiKeySecret := c.Param("apiKey")
	if apiKeySecret == "" {
		for _, v := range values {
			if len(v) >= 10 {
				if _, err := service.NewApiKeyService(h.Core).FindBySecret(v); err == nil {
					apiKeySecret = v
					break
				}
			}
		}
	}
	apiKey, err := service.NewApiKeyService(h.Core).FindBySecret(apiKeySecret)
	if err != nil {
		c.JSON(200, gin.H{"success": false, "message": "Invalid API Key"})
		return
	}
	var cfg customConfig
	_ = json.Unmarshal([]byte(apiKey.WebhookConfig), &cfg)
	cardKey, machineCode := "", ""
	for _, p := range cfg.Params {
		if p.Type != "variable" {
			continue
		}
		switch p.Value {
		case "card_key":
			cardKey = firstNonEmpty(values[p.Key], values["card_key"], values["cardKey"])
		case "machine_code":
			machineCode = firstNonEmpty(values[p.Key], values["machine_code"], values["machineCode"])
		}
	}
	if cardKey == "" {
		cardKey = firstNonEmpty(values["card_key"], values["cardKey"])
	}
	var card *model.Card
	var useErr error
	if cardKey == "" {
		useErr = fmt.Errorf("Card Key is required")
	} else {
		if cardKey != "" && apiKey.EnableCardEncryption && !strings.Contains(cardKey, "$") {
			if decoded, decodeErr := util.Deobfuscate(cardKey); decodeErr != nil {
				useErr = fmt.Errorf("卡密格式错误或解密失败(Encrypted Card Key Required)")
			} else {
				cardKey = decoded
			}
		}
		if useErr == nil && cardKey != "" {
			card, useErr = service.NewCardService(h.Core).UseCard(cardKey, "custom_api", c.ClientIP(), apiKeySecret, machineCode, "get")
		} else if useErr == nil {
			useErr = fmt.Errorf("Card Key is required")
		}
	}
	statusKey := "success"
	if useErr != nil {
		statusKey = classifyCustomError(useErr.Error())
	} else {
		service.NewApiKeyService(h.Core).UpdateUsage(apiKey.ID)
	}
	statusCode := 200
	for _, sc := range cfg.StatusCodes {
		if sc.Key == statusKey {
			if n, err := strconv.Atoi(sc.Value); err == nil {
				statusCode = n
			}
		}
	}
	out := map[string]any{}
	for _, r := range cfg.Response {
		if r.Type == "fixed" {
			out[r.Key] = r.Value
			continue
		}
		out[r.Key] = customVariable(r.Value, card, apiKey, useErr, statusCode)
	}
	if len(cfg.Response) == 0 {
		out["code"] = statusCode
		out["message"] = errorMessage(useErr)
		out["success"] = useErr == nil
	}
	c.JSON(200, out)
}

func errorMessage(err error) string {
	if err == nil {
		return "验证成功"
	}
	return err.Error()
}

func classifyCustomError(msg string) string {
	switch {
	case strings.Contains(msg, "不存在") || strings.Contains(msg, "无效"):
		return "not_found"
	case strings.Contains(msg, "过期"):
		return "expired"
	case strings.Contains(msg, "续期合并"):
		return "merged"
	case strings.Contains(msg, "同机同规格"):
		return "spec_once_used"
	case strings.Contains(msg, "必须提供机器码"):
		return "machine_code_required"
	case strings.Contains(msg, "次数已用尽"):
		return "no_count"
	case strings.Contains(msg, "不允许重复验证"):
		return "reverify_denied"
	case strings.Contains(msg, "机器码不匹配") || strings.Contains(msg, "绑定机器"):
		return "machine_code_mismatch"
	case strings.Contains(msg, "停止使用") || strings.Contains(msg, "停用"):
		return "used"
	default:
		return "error"
	}
}

func customVariable(name string, card *model.Card, apiKey *model.ApiKey, err error, statusCode int) any {
	switch name {
	case "status_code":
		return statusCode
	case "message":
		if err != nil {
			return err.Error()
		}
		return "验证成功"
	case "success":
		if err == nil {
			return true
		}
		return false
	}
	if card == nil {
		return ""
	}
	switch name {
	case "card_key":
		return card.CardKey
	case "remaining_time":
		return formatRemainingTime(card)
	case "remaining_count":
		if card.CardType == "count" {
			return fmt.Sprintf("%d次", card.RemainingCount)
		}
		return "不限次数"
	case "expire_time":
		if card.ExpireTime == nil {
			return "永久有效"
		}
		return card.ExpireTime.Format("2006-01-02 15:04:05")
	case "card_type":
		if card.CardType == "count" {
			return "次数卡"
		}
		return "时间卡"
	case "card_status":
		if card.Status == 1 || card.Status == 4 {
			return "yes"
		}
		return "no"
	case "machine_code":
		return card.MachineCode
	}
	return ""
}

func formatRemainingTime(card *model.Card) string {
	if card.CardType == "count" || card.ExpireTime == nil {
		return "不限时间"
	}
	d := time.Until(*card.ExpireTime)
	if d <= 0 {
		return "0秒"
	}
	if d < time.Minute {
		return "少于1分钟"
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60
	if days > 0 {
		return fmt.Sprintf("%d天%d小时%d分钟", days, hours, minutes)
	}
	if hours > 0 {
		return fmt.Sprintf("%d小时%d分钟", hours, minutes)
	}
	return fmt.Sprintf("%d分钟", minutes)
}
