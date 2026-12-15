package handler

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/service"
	"xxgkami/backend/internal/util"
)

func (h *Handler) parseCreateCards(c *gin.Context) model.CreateCardsRequest {
	var req model.CreateCardsRequest
	var raw map[string]any
	if err := c.ShouldBindJSON(&raw); err == nil {
		getInt := func(keys ...string) int {
			for _, k := range keys {
				if v, ok := raw[k]; ok {
					switch n := v.(type) {
					case float64:
						return int(n)
					case string:
						i, _ := strconv.Atoi(n)
						return i
					}
				}
			}
			return 0
		}
		getStr := func(keys ...string) string {
			for _, k := range keys {
				if v, ok := raw[k]; ok {
					if s, ok := v.(string); ok {
						return s
					}
				}
			}
			return ""
		}
		getBool := func(keys ...string) bool {
			for _, k := range keys {
				if v, ok := raw[k]; ok {
					switch b := v.(type) {
					case bool:
						return b
					case string:
						return b == "true" || b == "1"
					case float64:
						return b == 1
					}
				}
			}
			return false
		}
		req.Count = getInt("count")
		req.CardType = getStr("card_type", "cardType")
		req.Duration = getInt("duration")
		req.TotalCount = getInt("total_count", "totalCount")
		req.VerifyMethod = getStr("verify_method", "verifyMethod")
		req.EncryptionType = getStr("encryption_type", "encryptionType")
		req.AllowReverify = getInt("allow_reverify", "allowReverify")
		if _, ok := raw["allow_reverify"]; ok {
			req.AllowReverifySet = true
		}
		if _, ok := raw["allowReverify"]; ok {
			req.AllowReverifySet = true
		}
		if id := getInt("api_key_id", "apiKeyId"); id > 0 {
			uid := uint(id)
			req.APIKeyID = &uid
		}
		req.StackTimeIfSameMachine = getBool("stack_time_if_same_machine", "stackTimeIfSameMachine")
		req.AllowSelfUnbind = getBool("allow_self_unbind", "allowSelfUnbind")
	}
	return req
}

func (h *Handler) CreateCards(c *gin.Context) {
	req := h.parseCreateCards(c)
	creatorID := uint(2)
	creatorName := "admin"
	if v, ok := c.Get("userID"); ok {
		if id, ok := v.(int); ok && id > 0 {
			creatorID = uint(id)
		}
	}
	if v, ok := c.Get("username"); ok {
		if s, ok := v.(string); ok && s != "" {
			creatorName = s
		}
	}
	cards, err := service.NewCardService(h.Core).CreateCards(req, "admin", creatorID, creatorName)
	if err != nil {
		HandleError(c, err)
		return
	}
	h.audit(c, "card.create", "批量生成卡密 "+strconv.Itoa(len(cards))+" 张")
	SuccessMsg(c, "卡密生成成功", cards)
}

func (h *Handler) ListAllCards(c *gin.Context) {
	Success(c, service.NewCardService(h.Core).ListAll())
}

func (h *Handler) ListCardsByAPIKey(c *gin.Context) {
	Success(c, service.NewCardService(h.Core).ListByAPIKey(paramUint(c, "apiKeyId")))
}

func (h *Handler) ListCardsByUser(c *gin.Context) {
	userID := paramUint(c, "userId")
	role, _ := c.Get("role")
	if role != "admin" && role != "super_admin" {
		own := h.currentUserID(c)
		if own == 0 {
			Fail(c, 401, "请先登录")
			return
		}
		userID = own
	}
	Success(c, service.NewCardService(h.Core).ListByUser(userID))
}

func (h *Handler) CardTrend(c *gin.Context) {
	// Java returns the trend map directly; OverviewPage reads res.dates/res.counts.
	c.JSON(200, service.NewCardService(h.Core).UsageTrend(queryInt(c, "days", 7)))
}

// resolveCardKey de-obfuscates a card key when the API key enables encrypted
// card keys. Invalid API keys are left for CardService.UseCard to report its
// standard 403 response.
func (h *Handler) resolveCardKey(apiKeySecret, cardKey string) (string, error) {
	if apiKeySecret == "" || cardKey == "" {
		return cardKey, nil
	}
	// Advanced card keys are self-contained signed bundles (iv$cipher$sig)
	// and are never obfuscated for transport.
	if strings.Contains(cardKey, "$") {
		return cardKey, nil
	}
	key, err := service.NewApiKeyService(h.Core).FindBySecret(apiKeySecret)
	if err != nil || !key.EnableCardEncryption {
		return cardKey, nil
	}
	decoded, err := util.Deobfuscate(cardKey)
	if err != nil {
		// Also accept a plain standard card key (the admin UI displays raw
		// keys); only reject strings that are neither de-obfuscatable nor a
		// plausible standard key.
		if len(cardKey) == 16 {
			return cardKey, nil
		}
		return "", service.NewAppError(400, "卡密格式错误或解密失败(Encrypted Card Key Required)")
	}
	return decoded, nil
}

func (h *Handler) UseCard(c *gin.Context) {
	var req model.CardUseRequest
	if c.Request.Method == "GET" {
		req.CardKey = firstNonEmpty(c.Query("card_key"), c.Query("cardKey"), c.Query("card"))
		req.DeviceID = firstNonEmpty(c.Query("device_id"), c.Query("deviceId"))
		req.IPAddress = c.Query("ip_address")
		req.MachineCode = firstNonEmpty(c.Query("machine_code"), c.Query("machineCode"))
		req.APIKey = firstNonEmpty(c.Query("api_key"), c.Query("apiKey"))
	} else {
		_ = c.ShouldBindJSON(&req)
		req.Normalize()
	}
	apiKey := firstNonEmpty(c.GetHeader("X-API-KEY"), req.APIKey)
	ip := firstNonEmpty(req.IPAddress, c.ClientIP())
	cardKey, err := h.resolveCardKey(apiKey, req.CardKey)
	if err != nil {
		HandleError(c, err)
		return
	}
	card, err := service.NewCardService(h.Core).UseCard(cardKey, req.DeviceID, ip, apiKey, req.MachineCode, "web")
	if err != nil {
		HandleError(c, err)
		return
	}
	if apiKey != "" {
		if key, keyErr := service.NewApiKeyService(h.Core).FindBySecret(apiKey); keyErr == nil {
			service.NewApiKeyService(h.Core).UpdateUsage(key.ID)
		}
	}
	c.JSON(200, gin.H{"success": true, "message": "卡密验证成功", "data": card})
}

func (h *Handler) AdminUpdateCard(c *gin.Context) {
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		Fail(c, 400, "请求参数错误")
		return
	}
	if err := service.NewCardService(h.Core).AdminUpdateCard(paramUint(c, "id"), body); err != nil {
		HandleError(c, err)
		return
	}
	h.audit(c, "card.update", "更新卡密 ID="+c.Param("id"))
	SuccessMsg(c, "卡密更新成功", nil)
}

func (h *Handler) AdminUpdateCardStatus(c *gin.Context) {
	var req struct {
		Status int `json:"status"`
	}
	_ = c.ShouldBindJSON(&req)
	msg, err := service.NewCardService(h.Core).UpdateAdminStatus(paramUint(c, "id"), req.Status)
	if err != nil {
		HandleError(c, err)
		return
	}
	h.audit(c, "card.status", "变更卡密状态 ID="+c.Param("id"))
	SuccessMsg(c, msg, nil)
}

func (h *Handler) DeleteCard(c *gin.Context) {
	if err := service.NewCardService(h.Core).Delete(paramUint(c, "id")); err != nil {
		HandleError(c, err)
		return
	}
	h.audit(c, "card.delete", "删除卡密 ID="+c.Param("id"))
	SuccessMsg(c, "卡密删除成功", nil)
}

func (h *Handler) CardDetail(c *gin.Context) {
	card, err := service.NewCardService(h.Core).GetByID(paramUint(c, "id"))
	if err != nil {
		HandleError(c, err)
		return
	}
	Success(c, card)
}

func (h *Handler) PublicCardQuery(c *gin.Context) {
	key := firstNonEmpty(c.Query("card_key"), c.Query("cardKey"), c.Query("card"))
	if key == "" {
		var req struct {
			CardKey      string `json:"card_key"`
			CardKeyCamel string `json:"cardKey"`
			Card         string `json:"card"`
		}
		if err := c.ShouldBindJSON(&req); err == nil {
			key = firstNonEmpty(req.CardKey, req.CardKeyCamel, req.Card)
		}
	}
	if key == "" {
		_ = c.Request.ParseForm()
		key = firstNonEmpty(c.PostForm("card_key"), c.PostForm("cardKey"), c.PostForm("card"))
	}
	if key == "" {
		Fail(c, 400, "请提供卡密")
		return
	}
	data, err := service.NewCardService(h.Core).QueryCard(key)
	if err != nil {
		HandleError(c, err)
		return
	}
	Success(c, data)
}

func (h *Handler) PublicMachineBindQuery(c *gin.Context) {
	var req struct {
		CardKey      string `json:"card_key"`
		CardKeyCamel string `json:"cardKey"`
	}
	_ = c.ShouldBindJSON(&req)
	result, err := service.NewCardService(h.Core).PublicMachineBindStatus(firstNonEmpty(req.CardKey, req.CardKeyCamel))
	if err != nil {
		HandleError(c, err)
		return
	}
	Success(c, result)
}

func (h *Handler) PublicMachineUnbind(c *gin.Context) {
	var req struct {
		CardKey      string `json:"card_key"`
		CardKeyCamel string `json:"cardKey"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := service.NewCardService(h.Core).PublicUnbindMachine(firstNonEmpty(req.CardKey, req.CardKeyCamel)); err != nil {
		HandleError(c, err)
		return
	}
	SuccessMsg(c, "解绑成功", nil)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
