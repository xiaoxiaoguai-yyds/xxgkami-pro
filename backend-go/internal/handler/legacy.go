package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/service"
	"xxgkami/backend/internal/util"
)

// legacyResponse mirrors the PHP api/verify.php response envelope.
type legacyResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

const legacyCardSalt = "xiaoxiaoguai_card_system_2024"

func legacyFail(c *gin.Context, status, code int, message string) {
	c.JSON(status, legacyResponse{Code: code, Message: message, Data: map[string]any{}})
}

// LegacyVerify implements the original PHP /api/verify.php contract, including
// its error codes and messages, so existing clients keep working after the Go
// migration. Both plain and advanced cards are supported.
func (h *Handler) LegacyVerify(c *gin.Context) {
	settings := &service.SettingsService{Core: h.Core}
	if !settings.Bool("api_enabled", true) {
		c.JSON(http.StatusForbidden, legacyResponse{Code: 2, Message: "API接口未启用", Data: nil})
		return
	}

	cardKey, deviceID, bodyAPIKey := legacyParams(c)
	apiKeySecret := strings.TrimSpace(c.GetHeader("X-API-KEY"))
	if apiKeySecret == "" && c.Request.Method == http.MethodGet {
		apiKeySecret = strings.TrimSpace(c.Query("api_key"))
	}
	if apiKeySecret == "" {
		apiKeySecret = bodyAPIKey
	}
	var apiKey model.ApiKey
	if apiKeySecret == "" || h.Core.DB.Where("api_key = ? AND status = 1", apiKeySecret).First(&apiKey).Error != nil {
		c.JSON(http.StatusUnauthorized, legacyResponse{Code: 4, Message: "API密钥无效或已禁用", Data: nil})
		return
	}
	h.Core.DB.Model(&model.ApiKey{}).Where("id = ?", apiKey.ID).Updates(map[string]any{
		"use_count":     gorm.Expr("COALESCE(use_count, 0) + 1"),
		"last_use_time": time.Now(),
	})

	if cardKey == "" {
		legacyFail(c, http.StatusBadRequest, 1, "请提供卡密")
		return
	}
	if deviceID == "" {
		legacyFail(c, http.StatusBadRequest, 1, "请提供设备ID")
		return
	}

	service.LockCardUse()
	defer service.UnlockCardUse()
	var card model.Card
	saltedHash := util.SHA1Hex(cardKey + legacyCardSalt)
	if err := h.Core.DB.Where("card_key = ? OR encrypted_key = ?", cardKey, saltedHash).First(&card).Error; err != nil {
		legacyFail(c, http.StatusBadRequest, 1, "无效的卡密")
		return
	}
	// Advanced time cards keep their expiry in card_status rather than cards.
	if card.CardType == "time" && card.ExpireTime == nil && card.EncryptionType == "advanced" {
		var status model.CardStatus
		if h.Core.DB.Where("card_hash = ?", card.EncryptedKey).First(&status).Error == nil && status.ExpireTime != nil {
			card.ExpireTime = status.ExpireTime
		}
	}
	if card.Status == 2 {
		legacyFail(c, http.StatusForbidden, 5, "此卡密已被管理员禁用")
		return
	}
	if card.Status == 4 {
		legacyFail(c, http.StatusForbidden, 1, "该卡密已用于续期合并，无法再次使用")
		return
	}
	if card.CardType == "count" && card.Status == 1 && card.RemainingCount <= 0 {
		legacyFail(c, http.StatusForbidden, 7, "此卡密使用次数已用完")
		return
	}
	if card.CardType == "time" && card.Status == 1 && card.ExpireTime != nil && card.ExpireTime.Before(time.Now()) {
		legacyFail(c, http.StatusForbidden, 1, "卡密已过期")
		return
	}
	verifyMethod := "get"
	if c.Request.Method == http.MethodPost {
		verifyMethod = "post"
	}

	if card.Status == 1 {
		if card.DeviceID == deviceID {
			if card.AllowReverify == 0 {
				legacyFail(c, http.StatusForbidden, 6, "此卡密不允许重复验证")
				return
			}
			if card.CardType == "count" && card.RemainingCount > 0 {
				now := time.Now()
				h.Core.DB.Model(&card).Updates(map[string]any{"remaining_count": card.RemainingCount - 1, "use_time": now})
				if card.EncryptionType == "advanced" {
					h.Core.DB.Model(&model.CardStatus{}).Where("card_hash = ?", card.EncryptedKey).Updates(map[string]any{"remain_count": card.RemainingCount - 1, "last_use_time": now})
				}
				card.RemainingCount--
				card.UseTime = &now
				c.JSON(http.StatusOK, legacyResponse{Code: 0, Message: fmt.Sprintf("验证成功，剩余次数：%d", card.RemainingCount), Data: legacyCardData(&card, true)})
				return
			}
			if card.EncryptionType == "advanced" {
				h.Core.DB.Model(&model.CardStatus{}).Where("card_hash = ?", card.EncryptedKey).Update("last_use_time", time.Now())
			}
			c.JSON(http.StatusOK, legacyResponse{Code: 0, Message: "验证成功(重复验证)", Data: legacyCardData(&card, card.CardType == "count")})
			return
		}
		if card.DeviceID == "" {
			h.Core.DB.Model(&card).Updates(map[string]any{"device_id": deviceID, "verify_method": verifyMethod})
			card.DeviceID, card.VerifyMethod = deviceID, verifyMethod
			c.JSON(http.StatusOK, legacyResponse{Code: 0, Message: "验证成功 (重新绑定设备)", Data: legacyCardData(&card, card.CardType == "count")})
			return
		}
		legacyFail(c, http.StatusBadRequest, 1, "此卡密已被其他设备使用")
		return
	}

	// status == 0: first activation
	now := time.Now()
	updates := map[string]any{"status": 1, "use_time": now, "verify_method": verifyMethod, "device_id": deviceID}
	card.Status, card.UseTime, card.VerifyMethod, card.DeviceID = 1, &now, verifyMethod, deviceID
	if card.CardType == "time" {
		if card.Duration > 0 {
			expire := now.AddDate(0, 0, card.Duration)
			updates["expire_time"] = expire
			card.ExpireTime = &expire
		}
		h.Core.DB.Model(&card).Updates(updates)
		if card.EncryptionType == "advanced" {
			h.Core.DB.Model(&model.CardStatus{}).Where("card_hash = ?", card.EncryptedKey).Updates(map[string]any{"expire_time": card.ExpireTime, "last_use_time": now})
		}
		c.JSON(http.StatusOK, legacyResponse{Code: 0, Message: "验证成功", Data: legacyCardData(&card, false)})
		return
	}
	remaining := card.TotalCount - 1
	updates["remaining_count"] = remaining
	card.RemainingCount = remaining
	h.Core.DB.Model(&card).Updates(updates)
	if card.EncryptionType == "advanced" {
		h.Core.DB.Model(&model.CardStatus{}).Where("card_hash = ?", card.EncryptedKey).Updates(map[string]any{"remain_count": remaining, "last_use_time": now})
	}
	c.JSON(http.StatusOK, legacyResponse{Code: 0, Message: fmt.Sprintf("验证成功，剩余次数：%d", remaining), Data: legacyCardData(&card, true)})
}

func legacyParams(c *gin.Context) (string, string, string) {
	if c.Request.Method == http.MethodPost {
		raw := map[string]any{}
		// Consume the body according to its real content type. Calling
		// ShouldBindJSON unconditionally would swallow form-encoded bodies and
		// break classic PHP clients that post card_key/device_id as a form.
		if strings.Contains(strings.ToLower(c.ContentType()), "json") {
			_ = c.ShouldBindJSON(&raw)
		}
		_ = c.Request.ParseForm()
		for k, v := range c.Request.PostForm {
			if len(v) > 0 {
				raw[k] = v[0]
			}
		}
		for k, v := range c.Request.URL.Query() {
			if _, exists := raw[k]; !exists && len(v) > 0 {
				raw[k] = v[0]
			}
		}
		return rawString(raw, "card_key"), rawString(raw, "device_id"), rawString(raw, "api_key")
	}
	return strings.TrimSpace(c.Query("card_key")), strings.TrimSpace(c.Query("device_id")), strings.TrimSpace(c.Query("api_key"))
}

func legacyCardData(card *model.Card, count bool) map[string]any {
	data := map[string]any{
		"card_key":       card.CardKey,
		"status":         card.Status,
		"use_time":       formatTime(card.UseTime),
		"card_type":      card.CardType,
		"device_id":      card.DeviceID,
		"allow_reverify": card.AllowReverify,
	}
	if count {
		data["total_count"] = card.TotalCount
		data["remaining_count"] = card.RemainingCount
	} else {
		data["expire_time"] = formatTime(card.ExpireTime)
		if card.CardType == "time" {
			data["duration"] = card.Duration
		}
	}
	return data
}

// LegacyQuery preserves the original stub endpoint's JSON behaviour.
func (h *Handler) LegacyQuery(c *gin.Context) {
	c.JSON(http.StatusOK, legacyResponse{Code: 0, Message: "ok", Data: map[string]any{}})
}

func formatTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02 15:04:05")
}

func rawString(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}
