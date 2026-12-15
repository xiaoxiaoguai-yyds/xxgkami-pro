package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/util"
)

type CardService struct {
	Core *Core
}

// cardUseMu serialises the read-modify-write section of card usage. A single
// process-wide lock is sufficient because card usage itself is low-frequency
// compared with API reads; multi-replica deployments additionally rely on the
// database unique constraints for correctness.
var cardUseMu sync.Mutex

// LockCardUse / UnlockCardUse let alternative verification endpoints (the
// legacy PHP-compatible API) participate in the same process-wide card usage
// lock so a count card cannot be consumed twice by concurrent requests.
func LockCardUse()   { cardUseMu.Lock() }
func UnlockCardUse() { cardUseMu.Unlock() }

func NewCardService(core *Core) *CardService { return &CardService{Core: core} }

// CreateCards creates standard or advanced-encrypted cards.
func (s *CardService) CreateCards(req model.CreateCardsRequest, creatorType string, creatorID uint, creatorName string) ([]model.Card, error) {
	if req.Count <= 0 || req.Count > 1000 {
		return nil, NewAppError(400, "生成数量必须在 1-1000 之间")
	}
	if req.CardType == "" {
		req.CardType = "time"
	}
	if req.CardType == "time" && req.Duration <= 0 {
		return nil, NewAppError(400, "时间卡时长必须大于 0")
	}
	if req.CardType == "count" && req.TotalCount <= 0 {
		return nil, NewAppError(400, "次数卡次数必须大于 0")
	}
	if req.VerifyMethod == "" {
		req.VerifyMethod = "web"
	}
	if req.AllowReverify == 0 && !req.AllowReverifySet {
		req.AllowReverify = 1
	}
	if strings.EqualFold(req.EncryptionType, "advanced") {
		return s.createAdvancedCards(req, creatorType, creatorID, creatorName)
	}
	return s.createStandardCards(req, creatorType, creatorID, creatorName)
}

func (s *CardService) createStandardCards(req model.CreateCardsRequest, creatorType string, creatorID uint, creatorName string) ([]model.Card, error) {
	now := time.Now()
	cards := make([]model.Card, 0, req.Count)
	for i := 0; i < req.Count; i++ {
		key := strings.ToUpper(strings.ReplaceAll(util.NewUUIDCompact(), "-", "")[:16])
		card := model.Card{
			CardKey: key, EncryptedKey: util.SHA1Hex(key), Status: 0, CreateTime: &now,
			Duration: req.Duration, VerifyMethod: req.VerifyMethod, AllowReverify: req.AllowReverify,
			EncryptionType: "sha1", CardType: req.CardType, TotalCount: req.TotalCount, RemainingCount: req.TotalCount,
			CreatorType: creatorType, CreatorID: creatorID, CreatorName: creatorName,
			APIKeyID: req.APIKeyID, StackTimeIfSameMachine: req.StackTimeIfSameMachine && req.CardType == "time",
			AllowSelfUnbind: req.AllowSelfUnbind,
		}
		cards = append(cards, card)
	}
	if err := s.Core.DB.Create(&cards).Error; err != nil {
		return nil, err
	}
	s.Core.Hooks.Dispatch("card.created", map[string]any{"count": len(cards), "cardType": req.CardType, "creator": creatorName})
	s.Core.Chain.Append(fmt.Sprintf("card.created count=%d type=%s creator=%s", len(cards), req.CardType, creatorName))
	return cards, nil
}

func (s *CardService) createAdvancedCards(req model.CreateCardsRequest, creatorType string, creatorID uint, creatorName string) ([]model.Card, error) {
	now := time.Now()
	cards := make([]model.Card, 0, req.Count)
	ciphers := make([]model.CardCipher, 0, req.Count)
	statuses := make([]model.CardStatus, 0, req.Count)
	for i := 0; i < req.Count; i++ {
		cardID := util.NewUUIDCompact() + util.NewUUIDCompact()
		payloadExpire := now.AddDate(100, 0, 0).Unix()
		if req.Duration > 0 {
			payloadExpire = now.AddDate(0, 0, req.Duration*2).Unix()
		}
		payload := util.AdvancedCardPayload{CardID: cardID, ExpireTime: payloadExpire, TotalCount: req.TotalCount, Nonce: util.RandomHex(16)}
		cardKey, cardHash, err := s.Core.Keys.BuildAdvancedCardKey(payload)
		if err != nil {
			return nil, err
		}
		parts := strings.Split(cardKey, "$")
		ciphers = append(ciphers, model.CardCipher{CardHash: cardHash, CipherData: parts[1], SignData: parts[2], Salt: "global", IV: parts[0], CreateTime: &now})
		statuses = append(statuses, model.CardStatus{CardHash: cardHash, RemainCount: req.TotalCount, TotalCount: req.TotalCount, IsValid: 1})
		cardType := req.CardType
		if req.TotalCount > 0 {
			cardType = "count"
		}
		cards = append(cards, model.Card{
			CardKey: cardKey, EncryptedKey: cardHash, Status: 0, CreateTime: &now,
			Duration: req.Duration, VerifyMethod: req.VerifyMethod, AllowReverify: req.AllowReverify,
			EncryptionType: "advanced", CardType: cardType, TotalCount: req.TotalCount, RemainingCount: req.TotalCount,
			CreatorType: creatorType, CreatorID: creatorID, CreatorName: creatorName,
			APIKeyID: req.APIKeyID, StackTimeIfSameMachine: req.StackTimeIfSameMachine && cardType == "time",
			AllowSelfUnbind: req.AllowSelfUnbind,
		})
	}
	err := s.Core.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&ciphers).Error; err != nil {
			return err
		}
		if err := tx.Create(&statuses).Error; err != nil {
			return err
		}
		return tx.Create(&cards).Error
	})
	if err != nil {
		return nil, err
	}
	s.Core.Hooks.Dispatch("card.created", map[string]any{"count": len(cards), "cardType": req.CardType, "encryption": "advanced", "creator": creatorName})
	s.Core.Chain.Append(fmt.Sprintf("card.created count=%d type=%s encryption=advanced creator=%s", len(cards), req.CardType, creatorName))
	return cards, nil
}

// UseCard is the unified verification path shared by /cards/use, /v1/use_card
// and the legacy PHP-compatible API.
func (s *CardService) UseCard(cardKey, deviceID, ip, apiKeySecret, machineCode, verifyMethod string) (*model.Card, error) {
	if strings.Contains(cardKey, "$") {
		return s.useAdvancedCard(cardKey, deviceID, ip, apiKeySecret, machineCode, verifyMethod)
	}
	var apiKey *model.ApiKey
	if apiKeySecret != "" {
		var err error
		apiKey, err = NewApiKeyService(s.Core).FindBySecret(apiKeySecret)
		if err != nil {
			return nil, NewAppError(403, "Invalid API Key")
		}
		if apiKey.Status != 1 {
			return nil, NewAppError(403, "API Key is disabled")
		}
	}
	var card model.Card
	if err := s.Core.DB.Where("card_key = ?", cardKey).First(&card).Error; err != nil {
		return nil, NewAppError(400, "卡密不存在")
	}
	if card.APIKeyID != nil && (apiKey == nil || *card.APIKeyID != apiKey.ID) {
		return nil, NewAppError(403, "该卡密为专属卡密，当前API密钥无法使用")
	}
	if apiKey != nil && apiKey.RequireMachineCode && strings.TrimSpace(machineCode) == "" {
		return nil, NewAppError(400, "当前 API 密钥要求核销时必须提供机器码")
	}
	if card.Status == 2 {
		if card.UseTime != nil {
			return nil, NewAppError(403, "卡密被停止使用")
		}
		return nil, NewAppError(403, "卡密已停用")
	}
	if card.Status == 4 {
		return nil, NewAppError(403, "该卡密已用于续期合并，无法再次使用")
	}
	if card.Status == 1 && card.MachineCode == "" && machineCode != "" {
		s.Core.DB.Model(&card).Updates(map[string]any{"machine_code": machineCode, "device_id": deviceID})
		card.MachineCode, card.DeviceID = machineCode, deviceID
	}
	if card.MachineCode != "" {
		if machineCode == "" {
			return nil, NewAppError(403, "该卡密已绑定机器，请提供机器码")
		}
		if card.MachineCode != machineCode {
			return nil, NewAppError(403, "机器码不匹配，该卡密已绑定其他设备")
		}
	}
	if apiKey != nil {
		if err := s.assertMachineSpecAllows(apiKey, &card, machineCode); err != nil {
			return nil, err
		}
	}

	cardUseMu.Lock()
	defer cardUseMu.Unlock()
	// Re-read under the lock: a concurrent request may have activated or
	// consumed the card between the checks above and this point.
	if err := s.Core.DB.First(&card, card.ID).Error; err != nil {
		return nil, NewAppError(400, "卡密不存在")
	}
	if card.Status == 2 {
		if card.UseTime != nil {
			return nil, NewAppError(403, "卡密被停止使用")
		}
		return nil, NewAppError(403, "卡密已停用")
	}
	if card.Status == 4 {
		return nil, NewAppError(403, "该卡密已用于续期合并，无法再次使用")
	}
	if card.MachineCode != "" && card.MachineCode != machineCode {
		if machineCode == "" {
			return nil, NewAppError(403, "该卡密已绑定机器，请提供机器码")
		}
		return nil, NewAppError(403, "机器码不匹配，该卡密已绑定其他设备")
	}
	if card.CardType == "time" {
		return s.useTimeCard(&card, deviceID, ip, machineCode, apiKey)
	}
	return s.useCountCard(&card, deviceID, ip, machineCode, apiKey)
}

func (s *CardService) effectiveExpire(card *model.Card) *time.Time {
	if card.ExpireTime != nil {
		return card.ExpireTime
	}
	if card.EncryptionType == "advanced" {
		var status model.CardStatus
		if err := s.Core.DB.Where("card_hash = ?", card.EncryptedKey).First(&status).Error; err == nil {
			return status.ExpireTime
		}
	}
	return nil
}

func (s *CardService) useTimeCard(card *model.Card, deviceID, ip, machineCode string, apiKey *model.ApiKey) (*model.Card, error) {
	now := time.Now()
	expire := s.effectiveExpire(card)
	if card.Status == 1 {
		if expire != nil && expire.Before(now) {
			return nil, NewAppError(403, "卡密已过期")
		}
		if card.AllowReverify == 0 {
			return nil, NewAppError(403, "该卡密不允许重复验证，验证次数已达上限(1次)")
		}
		s.Core.DB.Model(card).Update("use_time", now)
		card.UseTime = &now
		s.notifyCardConsumed(card, apiKey, ip)
		return card, nil
	}
	// Unused time card: try stacking on the same machine.
	if card.StackTimeIfSameMachine && machineCode != "" && card.Duration > 0 {
		anchor, err := s.findStackAnchor(card, machineCode)
		if err != nil {
			return nil, err
		}
		if anchor != nil {
			return s.extendAnchor(card, anchor, card.Duration, deviceID, ip, machineCode, apiKey)
		}
	}
	newExpire := now.AddDate(0, 0, card.Duration)
	updates := map[string]any{"status": 1, "use_time": now, "expire_time": newExpire, "device_id": deviceID, "ip_address": ip, "machine_code": machineCode}
	if err := s.Core.DB.Model(card).Updates(updates).Error; err != nil {
		return nil, err
	}
	card.Status, card.UseTime, card.ExpireTime, card.DeviceID, card.IPAddress, card.MachineCode = 1, &now, &newExpire, deviceID, ip, machineCode
	s.activateAdvancedExpire(card, newExpire)
	s.notifyCardConsumed(card, apiKey, ip)
	return card, nil
}

func (s *CardService) useCountCard(card *model.Card, deviceID, ip, machineCode string, apiKey *model.ApiKey) (*model.Card, error) {
	if card.Status == 1 && card.RemainingCount <= 0 {
		return nil, NewAppError(403, "卡密次数已用尽")
	}
	if card.RemainingCount <= 0 {
		return nil, NewAppError(403, "卡密次数已用尽")
	}
	now := time.Now()
	newRemain := card.RemainingCount - 1
	updates := map[string]any{"status": 1, "use_time": now, "remaining_count": newRemain, "device_id": deviceID, "ip_address": ip}
	if card.MachineCode == "" && machineCode != "" {
		updates["machine_code"] = machineCode
	}
	if err := s.Core.DB.Model(card).Updates(updates).Error; err != nil {
		return nil, err
	}
	card.Status, card.UseTime, card.RemainingCount, card.DeviceID, card.IPAddress = 1, &now, newRemain, deviceID, ip
	if card.EncryptionType == "advanced" {
		s.Core.DB.Model(&model.CardStatus{}).Where("card_hash = ?", card.EncryptedKey).Updates(map[string]any{
			"remain_count": newRemain, "last_use_time": now,
		})
	}
	s.notifyCardConsumed(card, apiKey, ip)
	return card, nil
}

func (s *CardService) findStackAnchor(consumed *model.Card, machineCode string) (*model.Card, error) {
	var candidates []model.Card
	err := s.Core.DB.Where("machine_code = ? AND card_type = 'time' AND status = 1 AND id <> ?", machineCode, consumed.ID).Find(&candidates).Error
	if err != nil {
		return nil, err
	}
	var best *model.Card
	var bestExpire time.Time
	now := time.Now()
	for i := range candidates {
		if (consumed.APIKeyID == nil) != (candidates[i].APIKeyID == nil) {
			continue
		}
		if consumed.APIKeyID != nil && *candidates[i].APIKeyID != *consumed.APIKeyID {
			continue
		}
		exp := s.effectiveExpire(&candidates[i])
		if exp == nil || exp.Before(now) {
			continue
		}
		if best == nil || exp.After(bestExpire) {
			best = &candidates[i]
			bestExpire = *exp
		}
	}
	return best, nil
}

func (s *CardService) extendAnchor(consumed, anchor *model.Card, duration int, deviceID, ip, machineCode string, apiKey *model.ApiKey) (*model.Card, error) {
	now := time.Now()
	base := now
	if expire := s.effectiveExpire(anchor); expire != nil && expire.After(now) {
		base = *expire
	}
	newExpire := base.AddDate(0, 0, duration)
	if err := s.Core.DB.Model(anchor).Update("expire_time", newExpire).Error; err != nil {
		return nil, err
	}
	s.activateAdvancedExpire(anchor, newExpire)
	if err := s.Core.DB.Model(consumed).Updates(map[string]any{
		"status": 4, "merged_into_card_id": anchor.ID, "use_time": now, "expire_time": nil,
		"machine_code": machineCode, "device_id": deviceID, "ip_address": ip,
	}).Error; err != nil {
		return nil, err
	}
	anchor.ExpireTime = &newExpire
	consumed.Status = 4
	consumed.MergedIntoCardID = &anchor.ID
	consumed.UseTime = &now
	consumed.ExpireTime = nil
	consumed.MachineCode = machineCode
	consumed.DeviceID = deviceID
	consumed.IPAddress = ip
	s.Core.Chain.Append(fmt.Sprintf("card.merged consumed=%d anchor=%d days=%d", consumed.ID, anchor.ID, duration))
	s.notifyCardConsumed(consumed, apiKey, ip)
	return anchor, nil
}

func (s *CardService) activateAdvancedExpire(card *model.Card, expire time.Time) {
	if card.EncryptionType == "advanced" {
		s.Core.DB.Model(&model.CardStatus{}).Where("card_hash = ?", card.EncryptedKey).Updates(map[string]any{"expire_time": expire, "is_valid": 1})
	}
}

func (s *CardService) useAdvancedCard(cardKey, deviceID, ip, apiKeySecret, machineCode, verifyMethod string) (*model.Card, error) {
	payload, cardHash, err := s.Core.Keys.ParseAdvancedCardKey(cardKey)
	if err != nil {
		return nil, NewAppError(400, err.Error())
	}
	var apiKey *model.ApiKey
	if apiKeySecret != "" {
		apiKey, err = NewApiKeyService(s.Core).FindBySecret(apiKeySecret)
		if err != nil {
			return nil, NewAppError(403, "Invalid API Key")
		}
		if apiKey.Status != 1 {
			return nil, NewAppError(403, "API Key is disabled")
		}
	}
	var card model.Card
	if err := s.Core.DB.Where("encrypted_key = ?", cardHash).First(&card).Error; err != nil {
		return nil, NewAppError(400, "卡密不存在或伪造")
	}
	if card.APIKeyID != nil && (apiKey == nil || *card.APIKeyID != apiKey.ID) {
		return nil, NewAppError(403, "该卡密为专属卡密，当前API密钥无法使用")
	}
	if apiKey != nil && apiKey.RequireMachineCode && strings.TrimSpace(machineCode) == "" {
		return nil, NewAppError(400, "当前 API 密钥要求核销时必须提供机器码")
	}
	if card.Status == 4 {
		return nil, NewAppError(403, "该卡密已用于续期合并，无法再次使用")
	}
	var status model.CardStatus
	if err := s.Core.DB.Where("card_hash = ?", cardHash).First(&status).Error; err != nil {
		return nil, NewAppError(400, "卡密不存在或伪造")
	}
	if status.IsValid == 0 || card.Status == 2 {
		if status.LastUseTime != nil || card.UseTime != nil {
			return nil, NewAppError(403, "卡密被停止使用")
		}
		return nil, NewAppError(403, "卡密已停用")
	}
	now := time.Now()
	if status.ExpireTime != nil && status.ExpireTime.Before(now) {
		return nil, NewAppError(403, "卡密已过期")
	}
	if card.Status == 1 && card.MachineCode == "" && machineCode != "" {
		s.Core.DB.Model(&card).Updates(map[string]any{"machine_code": machineCode, "device_id": deviceID})
		card.MachineCode = machineCode
	}
	if card.MachineCode != "" {
		if machineCode == "" {
			return nil, NewAppError(403, "该卡密已绑定机器，请提供机器码")
		}
		if card.MachineCode != machineCode {
			return nil, NewAppError(403, "机器码不匹配，该卡密已绑定其他设备")
		}
	}
	if apiKey != nil {
		if err := s.assertMachineSpecAllows(apiKey, &card, machineCode); err != nil {
			return nil, err
		}
	}

	isCount := card.CardType == "count" || (card.CardType == "" && payload.TotalCount > 0)
	if card.Status == 1 && card.AllowReverify == 0 && status.LastUseTime != nil {
		return nil, NewAppError(403, "该卡密不允许重复验证，验证次数已达上限(1次)")
	}

	cardUseMu.Lock()
	defer cardUseMu.Unlock()
	// Re-read the quota under the lock so concurrent requests cannot both
	// consume the last remaining use.
	if err := s.Core.DB.Where("card_hash = ?", cardHash).First(&status).Error; err != nil {
		return nil, NewAppError(400, "卡密不存在或伪造")
	}
	if isCount {
		if status.RemainCount <= 0 {
			return nil, NewAppError(403, "卡密次数已用尽")
		}
		newRemain := status.RemainCount - 1
		status.RemainCount = newRemain
		status.LastUseTime = &now
		if err := s.Core.DB.Model(&status).Updates(map[string]any{"remain_count": newRemain, "last_use_time": now}).Error; err != nil {
			return nil, err
		}
		updates := map[string]any{
			"status": 1, "use_time": now, "remaining_count": newRemain, "device_id": deviceID, "ip_address": ip,
		}
		if card.MachineCode == "" && machineCode != "" {
			updates["machine_code"] = machineCode
			card.MachineCode = machineCode
		}
		if err := s.Core.DB.Model(&card).Updates(updates).Error; err != nil {
			return nil, err
		}
		card.Status, card.UseTime, card.RemainingCount, card.DeviceID, card.IPAddress = 1, &now, newRemain, deviceID, ip
		s.notifyCardConsumed(&card, apiKey, ip)
		return &card, nil
	}

	// Time card.
	if card.Status == 1 {
		s.Core.DB.Model(&status).Update("last_use_time", now)
		s.Core.DB.Model(&card).Updates(map[string]any{"use_time": now, "device_id": deviceID, "ip_address": ip})
		card.UseTime = &now
		s.notifyCardConsumed(&card, apiKey, ip)
		return &card, nil
	}
	if card.StackTimeIfSameMachine && machineCode != "" && card.Duration > 0 {
		anchor, err := s.findStackAnchor(&card, machineCode)
		if err != nil {
			return nil, err
		}
		if anchor != nil {
			return s.extendAnchor(&card, anchor, card.Duration, deviceID, ip, machineCode, apiKey)
		}
	}
	newExpire := now.AddDate(0, 0, card.Duration)
	status.ExpireTime = &newExpire
	status.LastUseTime = &now
	if err := s.Core.DB.Model(&status).Updates(map[string]any{"expire_time": newExpire, "last_use_time": now}).Error; err != nil {
		return nil, err
	}
	if err := s.Core.DB.Model(&card).Updates(map[string]any{
		"status": 1, "use_time": now, "expire_time": newExpire, "device_id": deviceID, "ip_address": ip, "machine_code": machineCode,
	}).Error; err != nil {
		return nil, err
	}
	card.Status, card.UseTime, card.ExpireTime, card.DeviceID, card.IPAddress, card.MachineCode = 1, &now, &newExpire, deviceID, ip, machineCode
	s.notifyCardConsumed(&card, apiKey, ip)
	return &card, nil
}

// ---- machine-spec once rules ----

type machineSpecConfig struct {
	Enabled bool `json:"enabled"`
	Rules   []struct {
		SpecKey    string `json:"spec_key"`
		CardType   string `json:"card_type"`
		Duration   int    `json:"duration"`
		TotalCount int    `json:"total_count"`
	} `json:"rules"`
}

func (s *CardService) assertMachineSpecAllows(apiKey *model.ApiKey, card *model.Card, machineCode string) error {
	if strings.TrimSpace(apiKey.MachineSpecOnceConfig) == "" {
		return nil
	}
	var cfg machineSpecConfig
	if err := json.Unmarshal([]byte(apiKey.MachineSpecOnceConfig), &cfg); err != nil || !cfg.Enabled {
		return nil
	}
	if machineCode == "" {
		return NewAppError(400, "已为该 API 密钥配置「同机同规格仅一次」限制，核销时必须提供机器码")
	}
	specKey := ""
	for _, rule := range cfg.Rules {
		if rule.CardType != "" && rule.CardType != card.CardType {
			continue
		}
		if rule.Duration > 0 && rule.Duration != card.Duration {
			continue
		}
		if rule.TotalCount > 0 && rule.TotalCount != card.TotalCount {
			continue
		}
		specKey = strings.TrimSpace(rule.SpecKey)
		break
	}
	if specKey == "" {
		specKey = fmt.Sprintf("%s:%d/%d", card.CardType, card.Duration, card.TotalCount)
	}
	var count int64
	s.Core.DB.Model(&model.ApiKeyMachineSpecRedemption{}).
		Where("api_key_id = ? AND machine_code = ? AND spec_key = ?", apiKey.ID, machineCode, specKey).Count(&count)
	if count > 0 {
		return NewAppError(400, "在当前 API 密钥下，该机器码已使用过此规格卡密，无法重复核销")
	}
	return nil
}

func (s *CardService) recordMachineSpec(apiKey *model.ApiKey, card *model.Card, machineCode string) {
	if apiKey == nil || machineCode == "" || apiKey.MachineSpecOnceConfig == "" {
		return
	}
	var cfg machineSpecConfig
	if err := json.Unmarshal([]byte(apiKey.MachineSpecOnceConfig), &cfg); err != nil || !cfg.Enabled {
		return
	}
	specKey := ""
	for _, rule := range cfg.Rules {
		if rule.CardType != "" && rule.CardType != card.CardType {
			continue
		}
		if rule.Duration > 0 && rule.Duration != card.Duration {
			continue
		}
		if rule.TotalCount > 0 && rule.TotalCount != card.TotalCount {
			continue
		}
		specKey = strings.TrimSpace(rule.SpecKey)
		break
	}
	if specKey == "" {
		specKey = fmt.Sprintf("%s:%d/%d", card.CardType, card.Duration, card.TotalCount)
	}
	_ = s.Core.DB.Create(&model.ApiKeyMachineSpecRedemption{APIKeyID: apiKey.ID, MachineCode: machineCode, SpecKey: specKey, CreateTime: time.Now()}).Error
}

func (s *CardService) notifyCardConsumed(card *model.Card, apiKey *model.ApiKey, ip string) {
	if apiKey != nil {
		s.recordMachineSpec(apiKey, card, card.MachineCode)
		(&WebhookService{Core: s.Core}).Trigger(apiKey, card, ip)
	}
	s.Core.Hooks.Dispatch("card.used", map[string]any{"cardId": card.ID, "cardKey": card.CardKey, "machineCode": card.MachineCode, "ip": ip})
	s.Core.Chain.Append(fmt.Sprintf("card.used id=%d type=%s machine=%s", card.ID, card.CardType, card.MachineCode))
	var order model.Order
	if err := s.Core.DB.Where("card_keys LIKE ?", "%"+card.CardKey+"%").First(&order).Error; err == nil {
		var user model.User
		if err := s.Core.DB.First(&user, order.UserID).Error; err == nil && user.Email != "" {
			go s.Core.Mail.SendCardUsedNotification(user.Email, card.CardKey, time.Now().Format("2006-01-02 15:04:05"))
		}
	}
}

// ---- admin operations ----

func (s *CardService) AdminUpdateCard(id uint, body map[string]any) error {
	var card model.Card
	if err := s.Core.DB.First(&card, id).Error; err != nil {
		return NewAppError(404, "卡密不存在")
	}
	updates := map[string]any{}
	oldDuration := card.Duration
	if v, ok := body["machine_code"]; ok {
		var mc string
		if v != nil {
			mc = strings.TrimSpace(fmt.Sprint(v))
		}
		if mc == "" {
			updates["machine_code"] = nil
			card.MachineCode = ""
		} else {
			updates["machine_code"] = mc
			card.MachineCode = mc
		}
	}
	if v, ok := body["duration"]; ok {
		if n, ok := toInt(v); ok {
			updates["duration"] = n
			card.Duration = n
		}
	}
	if v, ok := body["total_count"]; ok {
		if n, ok := toInt(v); ok {
			updates["total_count"] = n
			card.TotalCount = n
		}
	}
	if v, ok := body["remaining_count"]; ok {
		if n, ok := toInt(v); ok {
			updates["remaining_count"] = n
			card.RemainingCount = n
		}
	}
	if v, ok := body["allow_reverify"]; ok {
		if n, ok := toInt(v); ok {
			updates["allow_reverify"] = n
			card.AllowReverify = n
		}
	}
	if v, ok := body["stack_time_if_same_machine"]; ok {
		if b, ok := toBool(v); ok {
			updates["stack_time_if_same_machine"] = b
			card.StackTimeIfSameMachine = b
		}
	}
	if v, ok := body["allow_self_unbind"]; ok {
		if b, ok := toBool(v); ok {
			updates["allow_self_unbind"] = b
			card.AllowSelfUnbind = b
		}
	}
	// Recompute expiry when a time card's duration changed.
	if card.CardType == "time" && card.Duration != oldDuration && card.UseTime != nil {
		var newExpire time.Time
		if card.EncryptionType == "advanced" {
			base := s.effectiveExpire(&card)
			if base == nil {
				base = card.UseTime
			}
			newExpire = base.AddDate(0, 0, card.Duration-oldDuration)
		} else {
			newExpire = card.UseTime.AddDate(0, 0, card.Duration)
		}
		updates["expire_time"] = newExpire
		if card.EncryptionType == "advanced" {
			s.Core.DB.Model(&model.CardStatus{}).Where("card_hash = ?", card.EncryptedKey).Update("expire_time", newExpire)
		}
	}
	if card.EncryptionType == "advanced" && card.CardType == "count" {
		s.Core.DB.Model(&model.CardStatus{}).Where("card_hash = ?", card.EncryptedKey).
			Updates(map[string]any{"remain_count": card.RemainingCount, "total_count": card.TotalCount})
	}
	return s.Core.DB.Model(&card).Updates(updates).Error
}

func (s *CardService) UpdateAdminStatus(id uint, target int) (string, error) {
	var card model.Card
	if err := s.Core.DB.First(&card, id).Error; err != nil {
		return "", NewAppError(404, "卡密不存在")
	}
	switch target {
	case 2:
		if card.Status == 4 {
			return "", NewAppError(400, "该卡密已用于续期合并，无法暂停")
		}
		if err := s.Core.DB.Model(&card).Update("status", 2).Error; err != nil {
			return "", err
		}
		if card.EncryptionType == "advanced" {
			s.Core.DB.Model(&model.CardStatus{}).Where("card_hash = ?", card.EncryptedKey).Update("is_valid", 0)
		}
		if card.UseTime != nil {
			return "卡密已暂停；该卡密此前已激活，用户校验时将提示「卡密被停止使用」", nil
		}
		return "卡密已暂停", nil
	case 1:
		if card.Status != 2 {
			return "", NewAppError(400, "仅暂停状态的卡密可恢复启用")
		}
		restored := 0
		if card.UseTime != nil {
			restored = 1
		}
		if err := s.Core.DB.Model(&card).Update("status", restored).Error; err != nil {
			return "", err
		}
		if card.EncryptionType == "advanced" {
			s.Core.DB.Model(&model.CardStatus{}).Where("card_hash = ?", card.EncryptedKey).Update("is_valid", 1)
		}
		return "卡密已恢复启用", nil
	default:
		return "", NewAppError(400, "不支持的状态操作")
	}
}

func (s *CardService) Delete(id uint) error {
	var card model.Card
	if err := s.Core.DB.First(&card, id).Error; err != nil {
		return NewAppError(404, "卡密不存在")
	}
	return s.Core.DB.Transaction(func(tx *gorm.DB) error {
		if card.EncryptionType == "advanced" {
			tx.Where("card_hash = ?", card.EncryptedKey).Delete(&model.CardStatus{})
			tx.Where("card_hash = ?", card.EncryptedKey).Delete(&model.CardCipher{})
		}
		if card.APIKeyID != nil && card.MachineCode != "" {
			tx.Where("api_key_id = ? AND machine_code = ?", *card.APIKeyID, card.MachineCode).
				Delete(&model.ApiKeyMachineSpecRedemption{})
		}
		return tx.Delete(&model.Card{}, id).Error
	})
}

func (s *CardService) ListAll() []model.Card {
	var cards []model.Card
	s.Core.DB.Order("create_time DESC").Find(&cards)
	s.enrichExpires(cards)
	return cards
}

func (s *CardService) ListByAPIKey(apiKeyID uint) []model.Card {
	var cards []model.Card
	s.Core.DB.Where("api_key_id = ?", apiKeyID).Order("create_time DESC").Find(&cards)
	s.enrichExpires(cards)
	return cards
}

func (s *CardService) ListByUser(userID uint) []model.Card {
	var orders []model.Order
	s.Core.DB.Where("user_id = ?", userID).Find(&orders)
	keys := make([]string, 0)
	for _, o := range orders {
		for _, k := range strings.Split(o.CardKeys, ",") {
			if strings.TrimSpace(k) != "" {
				keys = append(keys, strings.TrimSpace(k))
			}
		}
	}
	if len(keys) == 0 {
		return []model.Card{}
	}
	var cards []model.Card
	s.Core.DB.Where("card_key IN ?", keys).Find(&cards)
	s.enrichExpires(cards)
	return cards
}

func (s *CardService) enrichExpires(cards []model.Card) {
	for i := range cards {
		if cards[i].CardType == "time" && cards[i].ExpireTime == nil && cards[i].EncryptionType == "advanced" {
			cards[i].ExpireTime = s.effectiveExpire(&cards[i])
		}
	}
}

func (s *CardService) UsageTrend(days int) map[string]any {
	if days <= 0 {
		days = 7
	}
	type row struct {
		Date  string
		Count int
	}
	var rows []row
	s.Core.DB.Model(&model.Card{}).
		Select("DATE(use_time) as date, COUNT(*) as count").
		Where("use_time >= ? AND status IN (1,4)", time.Now().AddDate(0, 0, -days)).
		Group("DATE(use_time)").Order("date ASC").Scan(&rows)
	byDate := map[string]int{}
	for _, r := range rows {
		day := r.Date
		if len(day) >= 10 {
			day = day[:10]
		}
		if day != "" {
			byDate[day] = r.Count
		}
	}
	dates := make([]string, 0, days)
	counts := make([]int, 0, days)
	for i := days - 1; i >= 0; i-- {
		d := time.Now().AddDate(0, 0, -i).Format("2006-01-02")
		dates = append(dates, d)
		counts = append(counts, byDate[d])
	}
	return map[string]any{"dates": dates, "counts": counts}
}

// ---- public machine binding ----

func (s *CardService) resolveCard(cardKey string) (*model.Card, error) {
	key := strings.TrimSpace(cardKey)
	var card model.Card
	if strings.Contains(key, "$") {
		_, hash, err := s.Core.Keys.ParseAdvancedCardKey(key)
		if err != nil {
			return nil, NewAppError(400, err.Error())
		}
		if err := s.Core.DB.Where("encrypted_key = ?", hash).First(&card).Error; err != nil {
			return nil, NewAppError(404, "卡密不存在")
		}
		return &card, nil
	}
	if err := s.Core.DB.Where("card_key = ?", key).First(&card).Error; err != nil {
		return nil, NewAppError(404, "卡密不存在")
	}
	return &card, nil
}

// QueryCard returns a public, non-consuming snapshot of a card. It is used by
// the user-facing "卡密查询" page; it never activates, decrements or rebinds a
// card, and it deliberately omits encrypted_key/creator/API-key metadata.
func (s *CardService) QueryCard(cardKey string) (map[string]any, error) {
	card, err := s.resolveCard(cardKey)
	if err != nil {
		return nil, err
	}
	cards := []model.Card{*card}
	s.enrichExpires(cards)
	c := cards[0]
	data := map[string]any{
		"card_key":          strings.TrimSpace(cardKey),
		"status":            c.Status,
		"card_type":         c.CardType,
		"duration":          c.Duration,
		"total_count":       c.TotalCount,
		"remaining_count":   c.RemainingCount,
		"allow_reverify":    c.AllowReverify,
		"allow_self_unbind": c.AllowSelfUnbind,
		"machine_code":      c.MachineCode,
		"device_id":         c.DeviceID,
	}
	if c.CreateTime != nil {
		data["create_time"] = c.CreateTime
	}
	if c.UseTime != nil {
		data["use_time"] = c.UseTime
	}
	if c.ExpireTime != nil {
		data["expire_time"] = c.ExpireTime
	}
	return data, nil
}

func (s *CardService) PublicMachineBindStatus(cardKey string) (map[string]any, error) {
	card, err := s.resolveCard(cardKey)
	if err != nil {
		return nil, err
	}
	data := map[string]any{"bound": card.MachineCode != "", "allowSelfUnbind": card.AllowSelfUnbind, "cardType": card.CardType}
	if card.MachineCode != "" {
		data["machineCode"] = card.MachineCode
		data["deviceId"] = card.DeviceID
	}
	return data, nil
}

func (s *CardService) PublicUnbindMachine(cardKey string) error {
	card, err := s.resolveCard(cardKey)
	if err != nil {
		return err
	}
	if card.Status == 4 {
		return NewAppError(400, "该卡密已用于续期合并，无法在此解绑，请联系管理员")
	}
	if !card.AllowSelfUnbind {
		return NewAppError(400, "该卡密不支持自主解绑")
	}
	if card.MachineCode == "" {
		return NewAppError(400, "该卡密未绑定设备，无法解绑")
	}
	machine := card.MachineCode
	if err := s.Core.DB.Model(card).Updates(map[string]any{"machine_code": nil, "device_id": nil}).Error; err != nil {
		return err
	}
	if card.APIKeyID != nil {
		s.Core.DB.Where("api_key_id = ? AND machine_code = ?", *card.APIKeyID, machine).Delete(&model.ApiKeyMachineSpecRedemption{})
	}
	return nil
}

func (s *CardService) GetByID(id uint) (*model.Card, error) {
	var card model.Card
	if err := s.Core.DB.First(&card, id).Error; err != nil {
		return nil, NewAppError(404, "卡密不存在")
	}
	cards := []model.Card{card}
	s.enrichExpires(cards)
	return &cards[0], nil
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	case string:
		var i int
		_, err := fmt.Sscanf(n, "%d", &i)
		return i, err == nil
	default:
		return 0, false
	}
}

func toBool(v any) (bool, bool) {
	switch b := v.(type) {
	case bool:
		return b, true
	case string:
		return b == "true" || b == "1", true
	case float64:
		return b != 0, true
	case int:
		return b != 0, true
	default:
		return false, false
	}
}

var errCardNotFound = errors.New("card not found")
