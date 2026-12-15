package service

import (
	"encoding/json"
	"time"

	"gorm.io/gorm"

	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/util"
)

type ApiKeyService struct{ Core *Core }

func NewApiKeyService(core *Core) *ApiKeyService { return &ApiKeyService{Core: core} }

func (s *ApiKeyService) List() ([]model.ApiKey, error) {
	var keys []model.ApiKey
	if err := s.Core.DB.Order("create_time DESC").Find(&keys).Error; err != nil {
		return nil, err
	}
	for i := range keys {
		var users []model.User
		s.Core.DB.Table("users").Joins("JOIN user_api_keys uak ON uak.user_id = users.id").
			Where("uak.api_key_id = ?", keys[i].ID).Find(&users)
		for j := range users {
			users[j].Password = ""
		}
		keys[i].AssignedUsers = users
		keys[i].UserCount = len(users)
		var cardCount int64
		s.Core.DB.Model(&model.Card{}).Where("api_key_id = ?", keys[i].ID).Count(&cardCount)
		keys[i].CardCount = int(cardCount)
	}
	return keys, nil
}

func (s *ApiKeyService) Get(id uint) (*model.ApiKey, error) {
	var key model.ApiKey
	if err := s.Core.DB.First(&key, id).Error; err != nil {
		return nil, NewAppError(404, "API密钥不存在")
	}
	return &key, nil
}

func (s *ApiKeyService) FindBySecret(secret string) (*model.ApiKey, error) {
	var key model.ApiKey
	if err := s.Core.DB.Where("api_key = ?", secret).First(&key).Error; err != nil {
		return nil, err
	}
	return &key, nil
}

func (s *ApiKeyService) Create(req model.ApiKeyRequest) (*model.ApiKey, error) {
	name := req.KeyName
	if name == "" {
		name = req.Name
	}
	now := time.Now()
	key := model.ApiKey{
		KeyName: name, APIKey: util.NewUUIDCompact(), KeyValue: util.NewUUID(), Name: "API Key",
		Description: req.Description, Status: 1, CreateTime: &now, UpdateTime: &now,
	}
	if req.EnableCardEncryption != nil {
		key.EnableCardEncryption = *req.EnableCardEncryption
	}
	if req.RequireMachineCode != nil {
		key.RequireMachineCode = *req.RequireMachineCode
	}
	if req.MachineSpecOnceConfig != nil {
		key.MachineSpecOnceConfig = jsonString(req.MachineSpecOnceConfig)
	}
	if err := s.Core.DB.Create(&key).Error; err != nil {
		return nil, err
	}
	return &key, nil
}

func (s *ApiKeyService) Update(id uint, req model.ApiKeyRequest) error {
	key, err := s.Get(id)
	if err != nil {
		return err
	}
	updates := map[string]any{"update_time": time.Now()}
	name := req.KeyName
	if name == "" {
		name = req.Name
	}
	if name != "" {
		updates["key_name"] = name
	}
	if req.Description != "" {
		updates["description"] = req.Description
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if req.EnableCardEncryption != nil {
		updates["enable_card_encryption"] = *req.EnableCardEncryption
	}
	if req.RequireMachineCode != nil {
		updates["require_machine_code"] = *req.RequireMachineCode
	}
	if req.MachineSpecOnceConfig != nil {
		updates["machine_spec_once_config"] = jsonString(req.MachineSpecOnceConfig)
	}
	if req.WebhookConfig != nil {
		updates["webhook_config"] = *req.WebhookConfig
	}
	return s.Core.DB.Model(key).Updates(updates).Error
}

func jsonString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case nil:
		return ""
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}

func (s *ApiKeyService) Delete(id uint) error {
	return s.Core.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("api_key_id = ?", id).Delete(&model.UserAPIKey{}).Error; err != nil {
			return err
		}
		if err := tx.Where("api_key_id = ?", id).Delete(&model.ApiKeyMachineSpecRedemption{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.ApiKey{}, id).Error
	})
}

func (s *ApiKeyService) AssignUser(apiKeyID, userID uint) error {
	var count int64
	s.Core.DB.Model(&model.UserAPIKey{}).Where("api_key_id = ? AND user_id = ?", apiKeyID, userID).Count(&count)
	if count > 0 {
		return nil
	}
	return s.Core.DB.Create(&model.UserAPIKey{UserID: userID, APIKeyID: apiKeyID, AssignTime: time.Now()}).Error
}

func (s *ApiKeyService) UnassignUser(apiKeyID, userID uint) error {
	return s.Core.DB.Where("api_key_id = ? AND user_id = ?", apiKeyID, userID).Delete(&model.UserAPIKey{}).Error
}

func (s *ApiKeyService) UpdateUsage(id uint) {
	s.Core.DB.Model(&model.ApiKey{}).Where("id = ?", id).Updates(map[string]any{
		"use_count": gorm.Expr("IFNULL(use_count, 0) + 1"), "last_use_time": time.Now(),
	})
}
