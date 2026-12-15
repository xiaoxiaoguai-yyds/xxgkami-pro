package service

import (
	"time"

	"xxgkami/backend/internal/model"
	"xxgkami/backend/internal/util"
)

// TenantService implements the roadmap "企业级功能/多租户".
type TenantService struct{ Core *Core }

func (s *TenantService) List() []model.Tenant {
	var rows []model.Tenant
	s.Core.DB.Order("id ASC").Find(&rows)
	return rows
}

func (s *TenantService) Create(name, code, plan string) (*model.Tenant, error) {
	if name == "" || code == "" {
		return nil, NewAppError(400, "租户名称和编码不能为空")
	}
	var count int64
	s.Core.DB.Model(&model.Tenant{}).Where("code = ?", code).Count(&count)
	if count > 0 {
		return nil, NewAppError(400, "租户编码已存在")
	}
	now := time.Now()
	tenant := model.Tenant{Name: name, Code: code, Plan: plan, Status: 1, CreateTime: &now}
	if tenant.Plan == "" {
		tenant.Plan = "standard"
	}
	if err := s.Core.DB.Create(&tenant).Error; err != nil {
		return nil, err
	}
	return &tenant, nil
}

func (s *TenantService) Update(id uint, name, plan string, status int) error {
	var tenant model.Tenant
	if err := s.Core.DB.First(&tenant, id).Error; err != nil {
		return NewAppError(404, "租户不存在")
	}
	return s.Core.DB.Model(&tenant).Updates(map[string]any{"name": name, "plan": plan, "status": status}).Error
}

func (s *TenantService) Delete(id uint) error {
	return s.Core.DB.Delete(&model.Tenant{}, id).Error
}

func (s *TenantService) ListClients() []model.OAuthClient {
	var rows []model.OAuthClient
	s.Core.DB.Order("id ASC").Find(&rows)
	return rows
}

func (s *TenantService) CreateClient(req model.OAuthClientRequest) (*model.OAuthClient, error) {
	if req.Name == "" {
		return nil, NewAppError(400, "应用名称不能为空")
	}
	now := time.Now()
	client := model.OAuthClient{
		ClientID: "xxg_" + util.RandomHex(12), ClientSecret: util.RandomHex(24), Name: req.Name,
		Scopes: req.Scopes, RedirectURIs: req.RedirectURIs, Status: req.Status, CreateTime: &now,
	}
	if client.Status == 0 {
		client.Status = 1
	}
	if err := s.Core.DB.Create(&client).Error; err != nil {
		return nil, err
	}
	return &client, nil
}

func (s *TenantService) UpdateClient(id uint, req model.OAuthClientRequest) error {
	var client model.OAuthClient
	if err := s.Core.DB.First(&client, id).Error; err != nil {
		return NewAppError(404, "应用不存在")
	}
	return s.Core.DB.Model(&client).Updates(map[string]any{"name": req.Name, "scopes": req.Scopes,
		"redirect_uris": req.RedirectURIs, "status": req.Status}).Error
}

func (s *TenantService) DeleteClient(id uint) error {
	return s.Core.DB.Delete(&model.OAuthClient{}, id).Error
}

func (s *TenantService) ClientCredentials(clientID, clientSecret string) (map[string]any, error) {
	var client model.OAuthClient
	if err := s.Core.DB.Where("client_id = ? AND client_secret = ? AND status = 1", clientID, clientSecret).First(&client).Error; err != nil {
		return nil, NewAppError(401, "invalid_client")
	}
	token, err := s.Core.JWT.Sign(util.JWTClaims{"role": "openapi", "clientId": client.ClientID, "scopes": client.Scopes}, client.ClientID, time.Hour)
	if err != nil {
		return nil, err
	}
	return map[string]any{"access_token": token, "token_type": "Bearer", "expires_in": 3600}, nil
}
